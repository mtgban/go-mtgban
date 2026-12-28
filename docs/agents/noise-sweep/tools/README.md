# Noise sweep tools

Scripts for the method in [`../README.md`](../README.md): fetching and ranking
the CI logs, keeping heavy work from exhausting the machine, and running a
sweep over many targets with Claude Code's `Workflow` tool. The method does not
depend on them.

They need `gh`, Go, and Python 3. `guard.sh`, `heavy.sh` and `memcheck.sh` are
written for macOS (`lockf`, `sysctl kern.memorystatus_level`).

## Where things live

| What | Default | Set it with |
|---|---|---|
| go-mtgban's checkout | `~/src/go-mtgban` | `GO_MTGBAN` |
| Scratch folder | `~/src/claude-scratchpad` | `MTGBAN_SCRATCH` |

The scratch folder holds `ci-sweep/<date>/` (one directory per sweep),
`worktrees/<repo>/<branch>` and `wiki/go-mtgban.wiki`, a clone of the wiki.
The orchestrators cannot read the environment: they take the scratch folder
from `args.dir`, and `args.scratch`, `src`, `repo` and `tools` override what
they derive from it.

## Logs

- `fetch.sh <dir>` pulls the latest completed run of every bantool workflow
  into `<dir>/logs/`.
- `parse.py <dir>` sorts each log's refusal lines into `<dir>/incidents/` and
  `<dir>/summary.tsv`, and prints a ranking.
- `ci_delta.py <before> [<after>]` compares two log directories per target.
  Explain a fall of more than 2% before anything else.

## Heavy work

- `guard.sh <dir>` runs in the background for the whole sweep. When memory runs
  low it stops this session's largest processes, writes
  `ci-sweep/.heavy/PAUSE` and exits. Remove `PAUSE` and start it again to go on.
- `heavy.sh <cmd...>` runs anything that builds or tests Go, loads a datastore
  or catalog, or parses a file over 50 MB. It does not start without a live
  guard, waits its turn, and stops its own command (exit 99) past the slot's
  limit:

  | slot | stops its command past | starts at free memory | gives up below |
  |---|---|---|---|
  | main | 9 GB (`HEAVY_MAX_GB`) | 40% | 25% |
  | second | 6 GB | 50% | 32% |

  The second slot exists only while `ci-sweep/.heavy/SLOT2` does. Set
  `HEAVY_MAIN=1` for a command known to pass 6 GB.
- `heavy_audit.py <transcript dir>` lists the agent commands that skipped
  `heavy.sh`. Run it early in every sweep.
- `memcheck.sh` prints the GB held by Claude's process tree and by every Go
  build or test process.
- `slim/` streams Magic's `AllPrintings.json` and TCGplayer catalog into small
  tables all agents can share, so neither file is loaded whole:
  `go run ./docs/agents/noise-sweep/tools/slim <AllPrintings> <catalog> <dir>/shared`.
- `probe/` answers lookups on a loaded datastore, one query per line on stdin:
  `go run ./docs/agents/noise-sweep/tools/probe <game> <datastore>`. Its doc
  comment lists the queries.

## Orchestrators

`noise-sweep-fable.js` is the one to use. All three run the same stages:
scope, analyze, challenge gaps, plan, implement, review, PR, follow up, report.

| Script | Plan review | Branch review | Sealed | Uses `heavy.sh` |
|---|---|---|---|---|
| `noise-sweep-fable.js` | Fable, in the run | Fable | yes | yes |
| `noise-sweep-codex.js` | Fable, in the run | Codex | no | no |
| `noise-sweep.js` | Codex, between two runs | Opus | no | no |

`Workflow` only takes a script inside the session's working directory, so copy
the orchestrator into an untracked folder there. `dir` and `date` are required:

| arg | Meaning |
|---|---|
| `dir`, `date` | the dated sweep directory, filled by `fetch.sh` and `parse.py`, and its date |
| `request` | the user's own words, quoted to every agent |
| `priorities` | this run's goals and preferences; they belong here, never in the script |
| `concurrency` | most agents alive at once, 3 by default |
| `models` | per-stage model overrides |
| `botReview` | part of the login of an automatic PR reviewer to wait for; empty waits for CI only |
| `maxReviewRounds`, `maxBotRounds` | review rounds before and after the PR opens |
| `only` | the plan items to run |
| `stopAfterPlan` | return `{units, plan}` after the plan |
| `seed` | finished work to start from, below |

### Continuing a run that stopped

Do not use `resumeFromRunId`: the limiter makes the order of calls depend on
timing, so a resume can start finished agents again. Start a new run from what
the old one finished:

1. `wfop.py <journal.jsonl> [seen]` prints what finished and what was running.
2. Pass it as `seed: {units, plan, items: {<id>: {impl, review, pr}}}`. An item
   counts as finished only with `status: 'done'` on its `impl` and
   `verdict: 'approve'` on its `review`.
3. When a run stopped during the analysis, `embed_seed.py <script> <seed.json>
   <out.js>` builds the finished units into a copy of `noise-sweep-fable.js`.

### Two runs with a Codex check

Run `noise-sweep.js` with `stopAfterPlan`, save its `units` and `plan` as
`<dir>/units.json` and `<dir>/plan.json`, and have `codex-verify.sh <dir>`
review them into `<dir>/codex-plan-review.md`. Revise the plan against that
review, then `build_seeded.py <dir> <plan.json> <out.js>` writes the script for
the second run.

### After a run

- Finish the items still blocked after `maxReviewRounds`, and compare the local
  sweep branches with the open PRs: a branch split off in review has none.
- Read each PR's unresolved threads again, and check that the bot's last review
  is on the current tip. A review that arrives late is not followed up.
- Save the report the run returns: its agents cannot write Markdown files with
  the Write tool. Correct its PR states before publishing it.
- Merge a go-mtgban PR that pairs with a datastore-gen one before that
  datastore publishes.

## PRs and evidence

- `precheck.sh [repo] [tip] [upstream]` prints what reviewers keep asking for
  in a branch's diff and messages. It never fails.
- `post_wiki.py <src.md> <Page-Name> <pr> <section>` puts evidence in the wiki
  clone and lists it on Home. Committing and pushing are left to you. Per
  listing tables go there, never in a commit under `docs/`.
- `strip_docs.py <worktree> [--apply]` rebuilds a branch without the `docs/`
  files it added. It needs `SWEEP_DIR`, and only prints without `--apply`.
