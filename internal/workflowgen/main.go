// Command workflowgen writes .github/workflows/bantool-<game>-<store>.yml,
// one file per row of targets, and removes any bantool workflow no row
// names. Edit the table in targets.go, then run go generate.
package main

//go:generate go run . -dir ../../.github/workflows

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
)

// workflow is one scheduled bantool run. The file name, the run name and
// the dispatch types are all spelled from Game and Store, and the site
// matches on each of them (cmd/bantool/workflows_test.go).
type workflow struct {
	Game  string
	Store string
	// Cron is one schedule, or several separated by "; " for a cadence no
	// single expression describes, such as every 45 minutes.
	Cron string
	// Paused keeps dispatch wiring but suspends the regular schedule.
	Paused bool
	// Group is the concurrency group shared with the vendor's other runs,
	// or empty for a run that starts whenever its cron fires.
	Group string
	// Affiliate is the repository variable holding the partner code.
	Affiliate string
	// Catalog passes the game's Cardmarket id map.
	Catalog bool
	// Runner is the runs-on label, as a JSON array, for a run too long for
	// a hosted runner; empty runs on ubuntu-latest.
	Runner string
	// Note is written as a comment above the triggers.
	Note string
}

// FileName is the file the workflow is written to.
func (w workflow) FileName() string {
	return "bantool-" + w.Game + "-" + w.Store + ".yml"
}

// Crons is every schedule in Cron, split into one per time of day it names.
// GitHub starts only a few runs a day for each schedule, however often it
// asks, so an hourly run needs 24 of them.
func (w workflow) Crons() ([]string, error) {
	var crons []string
	for cron := range strings.SplitSeq(w.Cron, "; ") {
		fields := strings.Fields(cron)
		if len(fields) != 5 {
			return nil, fmt.Errorf("%s: cron %q does not have five fields", w.FileName(), cron)
		}
		minutes, err := cronValues(fields[0], 59)
		if err != nil {
			return nil, fmt.Errorf("%s: cron %q: minute: %w", w.FileName(), cron, err)
		}
		hours, err := cronValues(fields[1], 23)
		if err != nil {
			return nil, fmt.Errorf("%s: cron %q: hour: %w", w.FileName(), cron, err)
		}
		for _, hour := range hours {
			for _, minute := range minutes {
				fields[0], fields[1] = strconv.Itoa(minute), strconv.Itoa(hour)
				crons = append(crons, strings.Join(fields, " "))
			}
		}
	}
	return crons, nil
}

// cronValues lists the values a cron field names, from 0 to limit: a comma
// separated list of "*", "8" or "8-20", where "*" and a range may take a
// "/step".
func cronValues(field string, limit int) ([]int, error) {
	var values []int
	for part := range strings.SplitSeq(field, ",") {
		span, stepText, hasStep := strings.Cut(part, "/")
		first, last, isRange := strings.Cut(span, "-")
		if span == "*" {
			first, last, isRange = "0", strconv.Itoa(limit), true
		}
		if !isRange {
			last = first
		}
		if !hasStep {
			stepText = "1"
		}

		from, errFrom := strconv.Atoi(first)
		to, errTo := strconv.Atoi(last)
		step, errStep := strconv.Atoi(stepText)
		err := errors.Join(errFrom, errTo, errStep)
		if err != nil {
			return nil, err
		}
		if from < 0 || to > limit || from > to || step < 1 || (hasStep && !isRange) {
			return nil, fmt.Errorf("unsupported value %q", part)
		}
		for value := from; value <= to; value += step {
			values = append(values, value)
		}
	}
	return values, nil
}

// CacheDatastore reports whether the run downloads the Magic datastore in
// a job of its own first. The other games read theirs from the bucket, and
// a self-hosted runner cannot restore what a hosted job cached.
func (w workflow) CacheDatastore() bool {
	return w.Game == "magic" && w.Runner == ""
}

// comment prefixes every line of s with "# ".
func comment(s string) string {
	return "# " + strings.ReplaceAll(s, "\n", "\n# ") + "\n"
}

// page is a workflow file. Its delimiters are << and >>, since the file
// itself is full of the ${{ }} expressions GitHub expands.
var page = template.Must(template.New("workflow").
	Delims("<<", ">>").
	Funcs(template.FuncMap{"comment": comment}).
	Parse(`name: <<.Game>> / <<.Store>>

<<with .Note>><<comment .>><<end ->>
on:
  workflow_dispatch: {}
  repository_dispatch:
    types: [<<.Game>>-<<.Store>>, <<.Game>>-all]
<<- if not .Paused>>
  schedule:
<<- range .Crons>>
    - cron: "<<.>>"
<<- end>>
<<- end>>

permissions:
  contents: read
<<with .Group>>
concurrency:
  group: <<.>>
  cancel-in-progress: false
  queue: max
<<end>>
jobs:
<<- if .CacheDatastore>>
  cache-datastore:
    uses: ./.github/workflows/cache-file.yml
    with:
      url: ${{ vars.DATASTORE_MAGIC }}
      path: "datastore/"
      game: "magic"
    secrets: inherit
<<end>>
<<- if and (eq .Game "magic") (not .CacheDatastore)>>
  # No cache-datastore job on a self-hosted runner: actions/cache cannot
  # restore there an entry a GitHub-hosted job saved (a documented gap,
  # confirmed live twice against this key). The datastore is read over
  # HTTPS straight from DATASTORE_MAGIC, which bantool reads
  # directly, and the id map straight from its bucket, as every game's is.
<<- end>>
  deploy:
    name: ${{ github.workflow }}
<<- if .CacheDatastore>>
    needs: [cache-datastore]
<<- end>>
    uses: ./.github/workflows/run-bantool.yml
    with:
      store: <<.Store>>
      game: "<<.Game>>"
<<- with .Affiliate>>
      affiliate: ${{ vars.<<.>> }}
<<- end>>
<<- if .CacheDatastore>>
      datastore-filepath: ${{ needs.cache-datastore.outputs.filepath }}
      datastore-cache-key: ${{ needs.cache-datastore.outputs.key }}
<<- else if eq .Game "magic">>
      datastore-filepath: ${{ vars.DATASTORE_MAGIC }}
<<- else>>
      datastore-filepath: b2://mtgban-datastore/<<.Game>>/<<.Game>>.json.xz
<<- end>>
<<- if .Catalog>>
      cardmarket-catalog-filepath: b2://mtgban-datastore/<<.Game>>/cardmarket_catalog.json.xz
<<- end>>
<<- with .Runner>>
      runs-on: '<<.>>'
<<- end>>
    secrets: inherit
`))

// write renders every target into dir and removes the bantool workflows
// there that no target names.
func write(dir string) error {
	want := map[string]bool{}
	for _, w := range targets {
		name := w.FileName()
		if want[name] {
			return errors.New("two targets write " + name)
		}
		want[name] = true

		var buf bytes.Buffer
		err := page.Execute(&buf, w)
		if err != nil {
			return err
		}
		err = os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644)
		if err != nil {
			return err
		}
	}

	paths, err := filepath.Glob(filepath.Join(dir, "bantool-*.yml"))
	if err != nil {
		return err
	}
	for _, path := range paths {
		if want[filepath.Base(path)] {
			continue
		}
		err := os.Remove(path)
		if err != nil {
			return err
		}
	}
	return nil
}

func main() {
	dir := flag.String("dir", "", "directory to write the workflows to (required)")
	flag.Parse()
	if *dir == "" {
		log.Fatalln("-dir is required: it is the directory whose bantool workflows are replaced")
	}

	err := write(*dir)
	if err != nil {
		log.Fatalln(err)
	}
}
