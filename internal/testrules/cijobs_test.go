package testrules

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/vocabulary"
)

// pathOfCall finds a call to vocabulary.PathOf.
var pathOfCall = regexp.MustCompile(`\bPathOf\(`)

// ciJob reads a job's one datastore variable and the go test line under it.
var ciJob = regexp.MustCompile(`(?m)^\s+([A-Z]+_PATH): .*\n\s+run: \|\n\s+go test (.*) -v$`)

// TestEveryGatedSuiteRunsUnderItsDatastore fails a package that reads a
// game's datastore variable, by name or through vocabulary.PathOf, when the ci.yml job exporting it does not run
// that package - otherwise the gated test just skips there forever with CI
// green. Every vocabulary.Games variable must also have matched ciJob, since
// a differently-shaped job would otherwise drop out of jobs silently and
// disable this very check for whatever it gates.
func TestEveryGatedSuiteRunsUnderItsDatastore(t *testing.T) {
	root := moduleRoot(t)
	ci, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	jobs := map[string][]string{}
	for _, m := range ciJob.FindAllStringSubmatch(string(ci), -1) {
		jobs[m[1]] = strings.Fields(m[2])
	}
	for _, env := range vocabulary.Games {
		if _, ok := jobs[env]; !ok {
			t.Errorf("no ci.yml job's go test line parsed for %s: either no job exports it, or its run block does not match ciJob's single-command shape", env)
		}
	}

	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Skip what the go tool itself skips below the root for ./... - a
		// dot- or underscore-prefixed name, or testdata - so a stray checkout
		// under e.g. .claude/worktrees never reaches this walk.
		name := d.Name()
		if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		pkg, _ := filepath.Rel(root, filepath.Dir(path))
		// PathOf reads whichever game's variable it is asked for, so a
		// suite calling it reads every one.
		readsAll := pathOfCall.Match(body)
		for env, patterns := range jobs {
			if !readsAll && !strings.Contains(string(body), `"`+env+`"`) {
				continue
			}
			covered := false
			for _, p := range patterns {
				dir := strings.TrimSuffix(strings.TrimPrefix(p, "./"), "/...")
				if pkg == dir || strings.HasPrefix(pkg, dir+"/") {
					covered = true
					break
				}
			}
			if !covered {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s reads %s, but the ci.yml job exporting it does not run ./%s/...", rel, env, pkg)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// ciJobHead opens a job under ci.yml's jobs: map.
var ciJobHead = regexp.MustCompile(`(?m)^  ([a-z0-9-]+):\n`)

// shardSelection is how every sharded job picks its packages: the Nth of
// `go list ./...` by matrix position, so the shards together cover the tree
// and a new package needs no edit here.
var shardSelection = []string{
	"SHARD: ${{ strategy.job-index }}",
	"SHARDS: ${{ strategy.job-total }}",
	"all=$(go list ./...)",
	`mapfile -t pkgs < <(awk -v n="$SHARDS" -v i="$SHARD" '(NR - 1) % n == i' <<< "$all")`,
	`test "${#pkgs[@]}" -gt 0`,
}

// goTestArgs reads a go test line's arguments up to a pipe.
var goTestArgs = regexp.MustCompile(`(?m)^\s+go test ([^|\n]*)`)

// TestShardedJobsRunTheWholeTree fails a ci.yml job split across a shard
// matrix that does not pick its packages by shardSelection, or whose go test
// names packages of its own: a hand-written list drops every package added
// after it, and the run stays green.
func TestShardedJobsRunTheWholeTree(t *testing.T) {
	ci, err := os.ReadFile(filepath.Join(moduleRoot(t), ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	heads := ciJobHead.FindAllSubmatchIndex(ci, -1)
	var sharded []string
	for i, h := range heads {
		end := len(ci)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		name, body := string(ci[h[2]:h[3]]), string(ci[h[1]:end])
		if !strings.Contains(body, "\n        shard: [") {
			continue
		}
		sharded = append(sharded, name)
		for _, want := range shardSelection {
			if !strings.Contains(body, want) {
				t.Errorf("%s is sharded but does not pick its packages with %q", name, want)
			}
		}
		calls := goTestArgs.FindAllStringSubmatch(body, -1)
		if len(calls) == 0 {
			t.Errorf("%s is sharded but runs no go test", name)
		}
		for _, c := range calls {
			for _, arg := range strings.Fields(c[1]) {
				// A package pattern: ./x/..., or an import path.
				if strings.HasPrefix(arg, ".") || strings.Contains(arg, "/") {
					t.Errorf("%s: go test names %s beside its shard's packages", name, arg)
				}
			}
			if !strings.Contains(c[1], `"${pkgs[@]}"`) {
				t.Errorf("%s: go test does not run its shard's packages", name)
			}
		}
	}
	// A job renamed or reshaped out of the match would disable this check.
	for _, want := range []string{"test-nodatastore", "test-magic", "race-magic"} {
		if !slices.Contains(sharded, want) {
			t.Errorf("%s is not split across a shard matrix", want)
		}
	}
}
