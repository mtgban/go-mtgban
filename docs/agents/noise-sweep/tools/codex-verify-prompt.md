You are verifying an action plan for go-mtgban, a trading-card market-data
platform (scrape store inventories and buylists, match every listing to a
canonical card uuid in `matcher`). You are in a read-only checkout of
origin/master. Do not modify anything.

Inputs (absolute paths):
- The plan: $SWEEP_DIR/plan.json
  (`items` = work items, one PR each; `deferred`, `known_limitations`, `gaps`).
- The analysts' findings the plan was built from:
  $SWEEP_DIR/units.json
  (per unit: targets with mapping %, findings with evidence, examples, files).
  Harness outputs (TSVs, probes) live under
  $SWEEP_DIR/an-<unit>/.
- The repo rules: AGENTS.md in this checkout, and
  docs/agents/noise-sweep/README.md.

The goals of this sweep (see also plan.json `rationale`): at least 99.6% mapping of real cards per
store:game (tokens and sealed out of scope), then less log noise. Prefer
simple fixes (one table row, a direct id mapping) over restructuring;
restructure only where the flow is wrong. Datastore gaps are rare: a "gap"
needs exhaustive proof. Vendors sometimes invent products; those are safe to
skip after a census. Newly released or unreleased sets are known limitations,
never hacked around. Items must be file-disjoint (no two items touch the same
file).

For EVERY plan item, check against the code on this checkout:
1. Is the root cause real? Open the cited files/functions and confirm the
   code does what the finding says. Say if it already got fixed on master.
2. Is the layer right (matcher table/rule vs scraper preprocess vs vendor
   id) per AGENTS.md "The one rule that matters" and its exceptions?
3. Is the approach the simplest that works? Name a simpler one if it exists
   (an existing table to extend, an id already published to map directly).
4. Could it move listings it should not (a shared matcher rule reaching other
   vendors; a skip rule matching real cards)? Name the risk concretely.
5. Are the `files` complete, and is the item file-disjoint from every other?
6. Is the verification concrete enough to prove before/after per listing?

Also: findings in units.json the plan dropped or deferred that look actionable
and cheap, and any plan item that should be deferred instead.

Output markdown: one section per item id with a verdict (OK / CHANGE /
DEFER / DROP) and the concrete reasons with file:line references; then a
"Missed" section and an "Overall" section. Be specific and terse. Do not
restate the plan.
