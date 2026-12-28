// noise-sweep-fable.js: the sweep in one run, with Fable reviewing the plan and
// every branch, sealed in scope, and heavy commands going through heavy.sh.
// README.md beside it has the args, the flow and how to continue a run that
// stopped.
export const meta = {
  name: 'noise-sweep',
  description: 'go-mtgban noise + price sweep: analyze, challenge gaps, plan, implement, review, PR, follow up, report',
  whenToUse: 'A full log/price audit over many store:game targets, once the CI logs and site captures sit in a dated sweep directory (see the mtgban-noise-sweep skill). Run preferences such as store priority go in args.priorities, not in the skill.',
  phases: [
    { title: 'Scope', detail: 'group the targets into file-disjoint analysis units' },
    { title: 'Analyze', detail: 'replay each unit through the production path, classify, measure mapping %' },
    { title: 'Challenge gaps', detail: 'try to refute every claimed datastore gap' },
    { title: 'Plan', detail: 'file-disjoint work items, one PR each' },
    { title: 'Plan review', detail: 'independent review and revision of the plan' },
    { title: 'Implement', detail: 'one worktree per item, plus review-round fixes' },
    { title: 'Review', detail: 'independent hostile review, up to maxReviewRounds' },
    { title: 'PR', detail: 'rebase, push, open PR, wait for CI (and the review bot if set)' },
    { title: 'Follow-up', detail: 'CI failures, bot blockers and relevant nits' },
    { title: 'Report', detail: 'per store:game before/after, gaps, known limitations' },
  ],
}

// args: see ARGS below. dir and date are required; everything else defaults.
const ARGS = Object.assign({
  scratch: '',              // the folder that holds ci-sweep/ and worktrees/; '' = read off dir
  src: '',                  // the folder that holds the checkouts; '' = the parent of scratch
  repo: '',                 // go-mtgban's checkout; '' = <src>/go-mtgban
  tools: '',                // this folder; '' = the one in repo
  concurrency: 3,
  maxReviewRounds: 3,
  botReview: '',            // login substring of an automatic PR reviewer; '' = wait for CI only
  request: '',              // the user's own words asking for this sweep, quoted to every agent
  priorities: '',           // this run's goals and store preferences, free text
  units: null,              // [{id, targets:['game--target'], hint}]; null = Scope builds them
  only: null,               // [item ids] to run from the plan; null = all
  seed: {},                 // crash recovery: {units, plan, items: {id: {impl, review, pr}}}
  models: {},
  stopAfterPlan: false,     // return {units, plan} so the plan can be verified outside the run
  maxBotRounds: 3,          // follow-up rounds against CI and the review bot
  target: '99.6%',
  sealed: true,             // audit sealed targets too, after cards
}, args || {})
if (!ARGS.dir || !ARGS.date) throw new Error('args.dir and args.date are required')
const M = Object.assign({ scope: 'opus', analyze: 'opus', challenge: 'opus', plan: 'sonnet', planReview: 'fable', implement: 'sonnet', review: 'fable', pr: 'sonnet', follow: 'opus', report: 'opus' }, ARGS.models)
const D = ARGS.dir
const SCRATCH = ARGS.scratch || D.split('/ci-sweep/')[0]
const SRC = ARGS.src || SCRATCH.slice(0, SCRATCH.lastIndexOf('/'))
const R = ARGS.repo || SRC + '/go-mtgban'
const TAG = 'sweep' + ARGS.date.slice(5).replace('-', '')
const ENV = ARGS.env || R + '/.env'
const TOOLS = ARGS.tools || R + '/docs/agents/noise-sweep/tools'
const HEAVY = TOOLS + '/heavy.sh'
const HTTPS = `git -c credential.helper= -c 'credential.helper=!gh auth git-credential'`

// Never more than `concurrency` agents alive; lower prio first, so items
// finish end to end instead of piling up in one stage.
let active = 0
const waiters = []
async function slot(prio, fn) {
  if (active >= ARGS.concurrency) await new Promise(r => { waiters.push({ prio, r }); waiters.sort((a, b) => a.prio - b.prio) })
  else active++
  try { return await fn() } finally { const w = waiters.shift(); if (w) w.r(); else active-- }
}
const run = (prio, prompt, opts) => slot(prio, () => agent(prompt, opts))

// A schema'd result missing its verdict field is a failure, not a pass.
function ok(x, field, want) {
  if (!x) return false
  if (x[field] === undefined) { log(`result without ${field}: ${JSON.stringify(x).slice(0, 160)}`); return false }
  return want === undefined || x[field] === want
}

const SEALED = `Sealed is in scope, after cards. A sealed scraper matches by the store id the product carries, then an outside id, then the name (AGENTS.md, "Adding a sealed scraper"). The ids live in mtgban/non-mtg-sealed (checkout ${SRC}/non-mtg-sealed, read-only for you; read its README from refs/remotes/origin/master): data/<game>/<SET>.yaml holds them, "proposed" ones are unconfirmed, review.yaml lists the unsettled, ignore.yaml what is not ours. Identify the right product, never the nearest name: pack against box against case against display, language, print run, wave, art, and bundle count must all agree. When names cannot decide, compare the product images (download the store's and TCGplayer's image to your own directory and look at both with Read), and keep both urls as evidence. A product no catalog lists, or an accessory, goes in ignore.yaml with a reason. Coverage has a ceiling: never force a match to raise it. Cardmarket pages sit behind a Cloudflare challenge: never fetch them in bursts and stop at the first challenge; use its published catalog and CardTrader's blueprint links instead.`

const COMMON = `Context: unattended go-mtgban log + price audit (${ARGS.date}).${ARGS.request ? ' The user asked for it in these words: "' + ARGS.request + '"' : ''} Nobody will answer questions: decide, proceed, record your reasoning, and return the structured result. A later user message that only asks for status or concerns other work does not cancel this task; one that stops or changes it does.
Data under ${D}: logs/<game>--<target>.log (latest completed CI run per bantool workflow), incidents/<game>--<target>.jsonl (one {tag,kind,head,ctx} per refusal), runs/index.tsv (run id, conclusion, sha), price/raw (site /reverse and /arbit captures, if present).
Method: read origin/master:docs/agents/noise-sweep/README.md, detectors.md and harnesses.md in ${R} first (git -C ${R} show origin/master:<path>). Older sweep material may give leads and reusable harness code but is NOT evidence: every number you report is measured fresh on origin/master and today's datastores.
Repo rules: never change the main checkout ${R} (read-only git -C is fine); work in your own worktree - an implementer's under ${SCRATCH}/worktrees/go-mtgban/<branch>, analysis/review stages' under ${D} (detached, removed when done) - from a fresh origin/master, never /tmp. Never git stash, never git add -A, never push master, never stack a PR on another PR's branch. Never run a command that clears a directory in place (rm -rf with a glob, git clean, --clear); remove a worktree with git worktree remove. In ${R} always write refs/remotes/origin/master, and never fetch into that ref by refspec (fetch to FETCH_HEAD). Datastores: set -a; . ${ENV}; set +a (never print values); stamp each datastore's mtime and size when you start.
Shell safety: never write in the main checkout ${R}. Chain every command that writes after a cd with &&, never ; (on 2026-11-12 a failed git worktree add left a ; chained cp sweep.env .env running in ${R} and it overwrote the user's .env). Run git from inside your own worktree: a stray origin/ or refs/ directory in a checkout makes origin/master ambiguous.
Git transport: if a fetch or push over ssh fails (the ssh agent can lose its keys), use HTTPS for that one command, e.g. git -c credential.helper= -c 'credential.helper=!gh auth git-credential' push https://github.com/mtgban/go-mtgban.git <branch>; never change the repo's git config for it.
Memory, the hardest rule of this run: it already hung the owner's computer once. 36 GB is shared with the owner's own apps.
- Run through ${HEAVY} <cmd...> EVERY command that builds, vets, lints or tests Go, loads a datastore or catalog (Go, python or jq alike), or parses any file over 50 MB. The machine has two slots, a main one and a smaller second one; it picks a free one or waits its turn, and stops a command that uses over 9 GB (6 GB in the second slot, where its message says to run again with HEAVY_MAIN=1 set) or leaves little memory free (exit 99: make it smaller, never just retry). Never start such a command outside it, never in the background with &, never two in one shell command.
- Magic's AllPrintings (690 MB) and TCGplayer catalog (560 MB) are never json.load-ed: use the slim tables in ${D}/shared/ (README.txt there says what each holds), or a compiled probe on the loaded backend. Answer many questions per load: collect the queries in a file and run them in one go.
- A network capture may run outside the slot only if it loads no datastore; one per agent, streaming to disk.
- If heavy.sh waits for long, it is another agent's turn: wait, do not work around it. Delete your own large intermediate files by name when done.
Test scope (the owner's rule): test only what the change reaches. A change inside one scraper package gets that package's tests, vet and lint with only its own game's datastore. A change in matcher/<game> runs go test ./... with that game's datastore alone. Only matcher/ core, mtgban/ or shared internal/ code gets the full gate. CI runs the whole tree on every push. Once the scoped tests pass, push with --no-verify.
Scope: cards first; Magic and other tokens are out of scope.${ARGS.sealed ? ' ' + SEALED : ' Sealed is out of scope.'} Datastore gaps are rare: a gap claim needs an exhaustive search of the LOADED backend (name substring, number, every set code, variant/promoTypes/finish, the vendor's own tcgplayer/scryfall/cardmarket ids). Sets released in the last ~3 weeks or not yet released have spotty upstream data: record them as known limitations, never hack around them.${ARGS.priorities ? '\nThis run\'s priorities: ' + ARGS.priorities : ''}`

const RULES = `Implementation rules (the reviewer blocks on each):
- Right layer: a wrong match is fixed in matcher, usually a table; a vendor's own misspelling or wrong id in that scraper. Tables before code; follow the sibling pattern; look for an existing derivation before adding a table. Vendor ids are theirs: do not override one by wording.
- Never assign an edition or number because it is the only printing that fits: go-mtgban#1366 sent Strike Zone's 'Flooded Strand (001)' to ZNE #1, and it is PNAT 2018. Store shelves usually copy TCGplayer group names, and TCGplayer numbers in its promo groups are its own, so find the card in that group of the published TCGplayer catalog (<game>-tcgplayer-catalog.json next to the datastores; ~560 MB, search it with LC_ALL=C grep -oE, never json.load), take the printing whose tcgplayerProductId is that product, check the sibling rows of the same table the same way, and put the product id in the PR body.
- A product for a printing that was never made is skipped, after a census of the whole shelf; a real printing the datastore carries is never dropped silently. An id-keyed price loop stays a plain lookup that drops misses.
- Measure through the production path, before and after, per listing: gained / lost / moved, every lost or moved listing a named correction. Shared matcher changes also need a regression corpus from a vendor that already works. Magic's golden testdata stays byte-identical (a change needing the Magic -u regen is wrong).
- Go: no defer for sequencing; matcher.Equals already folds case (never pair it with EqualFold); no function-call assignment folded into an if init statement, tests included; no arbitrary caps; blank imports last after a blank line. Comments inside functions at most two or three lines. No dedicated test and no paragraph comment for a trivial table row; a real rule gets a test pinned with rows copied verbatim from the datastore.
- Gate before any commit you keep: go build ./... ; the gofmt -s -l . of the toolchain go.mod names ($(GOTOOLCHAIN=$(awk '/^toolchain/{print $2}' go.mod) go env GOROOT)/bin/gofmt) ; go vet ./... ; scripts/lint.sh github.com/mgechev/revive@v1.17.1 ; go run honnef.co/go/tools/cmd/staticcheck@2026.2.2 on the touched packages ; the tests the change reaches (Test scope above) through ${HEAVY}, with the datastores sourced.
- Commits: "area: imperative summary" (game sub-packages use the full path), a short subject, a body of a few lines wrapped at 80 that describes exactly what that commit's own diff does, the number that proves it, never a pointer to a file; evidence (replay tables, per-listing diffs, sweep logs) stays in the sweep dir and a short PR-body summary, NEVER in a docs/ file committed to the repo; one commit per theme, matcher and scraper separate, each building alone; plain git commit with the repo's own identity (read back git log -1 --format='%an <%ae>': it must be what git config user.name and user.email say in ${R}); NO Co-Authored-By. Never commit zz_* harnesses, binaries, datastore JSON or CSVs; stage files by name.
- Extend an existing table before making a new one, above all a shared one: grep matcher and the scraper for a table or const that already covers the vocabulary and add the row there, in its own matcher commit when it is shared (promo types in matcher/magic/mtgjson.go PromoType*, language codes in matcher.LanguageCode2LanguageTag, store spellings of World Championship players in magic.parseWorldChampPrefix). Never a local copy of a matcher table or const in a scraper or callback; a new table only when nothing covers the vocabulary, and say what you searched.
- Never silence a "duplicate entry" or "aliasing detected" line just to quiet the log: two listings on one id usually means one of them is mis-matched. Root-cause each shape and silence only what is proven benign (the vendor listing one printing twice), naming the proof in the commit.
- No language tricks to implement a rule (defer, init-order, shadowing, panics/recover as control flow): a rule reads as plain sequential code or a table row. Prefer the simple fix (one table row, a direct id mapping) over restructuring; restructure only where the flow itself is wrong or the result is clearly more readable.
- A Magic sealed id of a store MTGJSON already carries (Card Kingdom, ABU, Cardmarket, CardTrader, Hareruya, Miniature Market and the like) never goes into non-mtg-sealed: list it in the upstream CSV for mtgjson/mtg-sealed-content (data/products/<SET>.yaml), which the main loop sends as a PR. Only a store MTGJSON has no id of (Bazaar of Magic, Game Nerdz) is settled in data/magic.
- In non-mtg-sealed (data items): edit data/<game>/*.yaml by hand or with its own tool, never outputs/; then go run ./cmd/sealedids validate -game <g> and build -game <g> (magic: -datastore the sweep's allprintings5.json) and commit data and outputs together. Confirming an id takes its store out of "proposed"; a wrong proposed id is moved to the right product or to ignore.yaml with a reason; a settled review.yaml entry is deleted. No comments in the YAML. Every id you confirm, move or ignore has evidence in your TSV: names, and image urls where the names did not decide. One store id sits on at most one product.
- Tests pin behaviour, not wording: no test that breaks on a slight vendor text revision, no test per trivial table row.
- A correct refusal is a silent skip, not a log line (the owner, 2026-12-19: "we shouldnt log this kind of refusals tho, just a silent skip would do"). It covers accessories, non-cards, foreign products and printings never made: the matching answers matcher.ErrUnsupported, or the loop skips the row, with no line, no counter and no summary tally. Prove it first: explain every row the skip covers, show no reachable product or printing exists for it under any name, and show no row that should land is caught. Key the skip on what makes the row not ours (the store's category, product type, language, an id), never on a whole refusal reason, so a real product we fail to match is still logged.
- What stays logged: duplicate-entry and aliasing lines, a new set lagging upstream, and any real product or printing that did not land. If the scraper misreads the wording, fix the parse instead of skipping: go-mtgban#1442 (MTG Seattle emblems/tokens) and #1443 (tcg_index wrong-finish rows) were closed for silencing rows that were not correct refusals.
- No new file just to hold one function or a small helper (go-mtgban#1435 added cardmarket/eventlinks.go for one export): put it in the existing file that owns its table or its caller.
- Never write the U+2014 em dash anywhere (code, comments, commits, PR text): use " - ", a comma or a new sentence. Never name a private repository in commits, PRs or comments.
- Upstream problems (datastore-gen / MTGJSON / Scryfall / a vendor: typos, wrong ids, missing links) that would simplify our code if fixed upstream: still land our own fix, and also write a CSV under ${D}/upstream/<source>-<topic>.csv (header row, one row per record with the vendor/catalog id, the current value, the correct value and the evidence) and name it in your record. The one exception: a printing the datastore already has but without its TCGplayer id (or with the wrong one) gets NO local product-id table; the products stay unpriced and the rows go only to a Scryfall CSV, name,set,cn,lang,scryfall_id,old_tcgplayer_id,new_tcgplayer_id, each checked live against Scryfall (go-mtgban#1326 was closed for this).`

const S = { type: 'string' }, SA = { type: 'array', items: S }, I = { type: 'integer' }
const LAYERS = ['scraper-table', 'scraper-code', 'matcher-alias', 'matcher-rule', 'vendor-noncard', 'vendor-id-wrong', 'one-product-two-printings', 'sealed-id', 'datastore-gap', 'new-set-known-limitation', 'correct-refusal', 'noise-only', 'ci-failure', 'benign-price', 'other']
const UNITS = { type: 'object', properties: { units: { type: 'array', items: { type: 'object', properties: { id: S, targets: SA, hint: S }, required: ['id', 'targets', 'hint'] } }, notes: S }, required: ['units'] }
const ANALYSIS = {
  type: 'object',
  properties: {
    unit: S, datastore_stamps: S, artifacts_dir: S, harnesses: SA, notes: S,
    targets: { type: 'array', items: { type: 'object', properties: {
      game: S, target: S, refusal_lines: I, distinct_listings: I, input_listings: I, landed_listings: I,
      mapping_pct: { type: 'number' }, mapping_method: S, projected_mapping_pct: { type: 'number' }, notes: S,
    }, required: ['game', 'target', 'refusal_lines', 'mapping_pct', 'mapping_method'] } },
    findings: { type: 'array', items: { type: 'object', properties: {
      id: S, title: S, games: SA, targets: SA,
      detector: { type: 'string', enum: ['refusal', 'spread', 'ratio', 'several-prices', 'census', 'silent-drop', 'ci-failure'] },
      layer: { type: 'string', enum: LAYERS }, lines: I, listings: I, dollars_at_stake: { type: 'number' },
      examples: SA, root_cause: S, evidence: S, proposed_fix: S, files_likely: SA, verification: S,
      confidence: { type: 'string', enum: ['high', 'medium', 'low'] }, actionable: { type: 'boolean' },
    }, required: ['id', 'title', 'games', 'targets', 'detector', 'layer', 'lines', 'examples', 'root_cause', 'evidence', 'proposed_fix', 'files_likely', 'confidence', 'actionable'] } },
  },
  required: ['unit', 'targets', 'findings', 'artifacts_dir'],
}
const GAPV = { type: 'object', properties: { finding_id: S, refuted: { type: 'boolean' }, evidence: S, revised_layer: { type: 'string', enum: LAYERS }, revised_fix: S, files_likely: SA, row_that_should_exist: S }, required: ['finding_id', 'refuted', 'evidence', 'revised_layer'] }
const PLAN = {
  type: 'object',
  properties: {
    items: { type: 'array', items: { type: 'object', properties: {
      id: S, title: S, priority: I, repo: { type: 'string', enum: ['go-mtgban', 'non-mtg-sealed', 'datastore-gen'] }, games: SA, targets: SA, finding_ids: SA, layers: SA, files: SA,
      problem: S, approach: S, tests_policy: S, verification: S, expected_gain: S, risk: S,
    }, required: ['id', 'title', 'priority', 'repo', 'finding_ids', 'files', 'problem', 'approach', 'verification', 'expected_gain'] } },
    deferred: { type: 'array', items: { type: 'object', properties: { finding_id: S, reason: S }, required: ['finding_id', 'reason'] } },
    known_limitations: { type: 'array', items: { type: 'object', properties: { finding_id: S, summary: S }, required: ['summary'] } },
    gaps: { type: 'array', items: { type: 'object', properties: { finding_id: S, summary: S }, required: ['summary'] } },
    rationale: S,
  },
  required: ['items', 'deferred', 'rationale'],
}
const IMPL = { type: 'object', properties: { item_id: S, status: { type: 'string', enum: ['done', 'blocked', 'no_change_needed'] }, worktree: S, branch: S, commits: SA, before: S, after: S, per_listing_diff: S, gate: S, notes: S }, required: ['item_id', 'status', 'worktree', 'branch', 'notes'] }
const REVIEW = { type: 'object', properties: { item_id: S, verdict: { type: 'string', enum: ['approve', 'changes_required', 'reject'] }, blockers: SA, nits: SA, summary: S }, required: ['item_id', 'verdict', 'blockers', 'summary'] }
const PRS = { type: 'object', properties: { item_id: S, pr_number: I, url: S, tip: S, ci_green: { type: 'boolean' }, failing_checks: SA, bot_state: S, bot_blockers: SA, bot_nits: SA, notes: S }, required: ['item_id', 'ci_green', 'notes'] }
const FOLLOW = { type: 'object', properties: { item_id: S, addressed: SA, skipped: SA, pushed: { type: 'boolean' }, ci_green: { type: 'boolean' }, new_bot_blockers: SA, new_bot_nits: SA, remaining_blockers: SA, notes: S }, required: ['item_id', 'addressed', 'skipped', 'pushed', 'notes'] }

// ---------------- Scope ----------------
phase('Scope')
let unitsIn = ARGS.seed.units ? null : ARGS.units
if (!ARGS.seed.units && !unitsIn) {
  const scoped = await run(0, `${COMMON}

You are the SCOPE stage. Build the analysis units for this sweep; you change nothing.
1. Confirm the data exists: ${D}/runs/index.tsv, ${D}/logs/*.log, ${D}/incidents/*.jsonl (and ${D}/price/raw if present). If the logs are missing, stop and return no units with a note saying which prep step to run.
2. Count refusal lines per game--target and kind from the incidents, setting aside tokens (Magic tokens dominate raw counts) and counting sealed targets apart. Note failed runs from runs/index.tsv.
${ARGS.sealed ? '2b. Add 2-4 sealed units: the *_sealed targets grouped by game (Pokemon alone, Yu-Gi-Oh alone, Magic alone, the rest together is a good split). Each also covers that game\'s files in non-mtg-sealed: the proposed ids nobody confirmed and the review.yaml entries. Put their counts in the hint.\n' : ''}3. Group the targets into 8-16 units a single analyst can finish: by vendor family and shared code (all Cardmarket non-Magic in one or two units, CardTrader Magic apart from CardTrader's other games, TCGplayer-family targets together, low-traffic stores together), so that later fixes rarely touch the same files across units. Add a 'price-log' unit (the "bought at 90% or more" and "bought at several prices" blocks in the logs) and, if captures exist, a 'price-site' unit (spreads from ${D}/price/raw), both with targets []. If there are no site captures, add a 'price-dumps' unit instead: cross-vendor spreads and same-store/same-condition/same-id price splits computed from the published dumps in b2://mtgban-dumps/<game>/<store>/ (keys B2_APPLICATION_KEY_ID_DUMPS and B2_APPLICATION_APP_KEY_DUMPS in the .env; export them as B2_APPLICATION_KEY_ID / B2_APPLICATION_KEY for the b2 CLI).
4. Each unit's hint: per-target line counts by kind, failed runs, and anything a reader would otherwise rediscover (e.g. id-first scrapers, vendors with no identifier).`, { label: 'scope', phase: 'Scope', model: M.scope, schema: UNITS })
  unitsIn = scoped && scoped.units
  if (!unitsIn || !unitsIn.length) return { stage: 'scope', scoped }
}

// ---------------- Analyze + challenge gaps ----------------
function analysisPrompt(u) {
  return `${COMMON}

You are the ANALYSIS stage for unit "${u.id}". Your output feeds a planner; you fix nothing and commit nothing.
Targets (game--target): ${u.targets.length ? u.targets.join(', ') : '(price unit: every target)'}
Scope notes: ${u.hint}
0. If ${D}/an-${u.id} already exists, a crash cut an earlier attempt at this same unit off today: continue from its captures, harnesses and TSVs instead of fetching again. A file being written at the crash can be cut short, so check that each one you reuse ends cleanly and has the rows its log claims; reuse its worktree.
1. Detached worktree: git -C ${R} fetch -q origin && git -C ${R} worktree add --detach ${D}/an-${u.id}/wk origin/master. Keep harnesses, TSVs and probes in ${D}/an-${u.id}/; remove the worktree at the end.
2. Per target, read the incidents and the raw log; set tokens and non-cards aside (and sealed, unless this is a sealed unit); group the rest into shapes.
3. Replay every refusal or candidate through the PRODUCTION path (the scraper's own resolve function, id-first where the scraper is) with a zz_*_test.go harness copied in and deleted after. One TSV row per distinct listing: input, verdict (landed / refused / skipped), where it landed.
4. Probe the loaded backend for every shape before deciding anything.
5. Classify each shape into a layer. For every actionable shape give the root cause (file:line), the fix, the files it touches and how to verify it (harness plus expected before/after counts). Check git log since the run's sha for a fix that already merged. A correct refusal must not be logged: give the silent skip that covers it, what it is keyed on, and proof that no row that should land is caught.
6. Mapping % per store:game: landed / (landed + refused) over distinct card listings, excluding tokens, sealed and verified non-cards; state the method. A sealed unit measures sealed products instead, per store:game, and also reports: ids proposed that are WRONG (with the right product), review.yaml entries that can be settled now (id, product or ignore reason, evidence), and the resolver rules that would stop the wrong ones. Write them all to ${D}/an-${u.id}/sealed-ids.tsv (game, store, id, store name, current product, right product or IGNORE, reason, evidence). Look for SILENT drops of real cards too (they count against mapping). Project the % after your proposed fixes.
7. Write ${D}/an-${u.id}/FINDINGS.md (vendor wording quoted exactly), then return. Finding ids look like "${u.id}/<slug>".`
}

function challengePrompt(u, res, g) {
  return `${COMMON}

You are a GAP CHALLENGER. Unit "${u.id}" called the finding below a datastore gap. Try hard to REFUTE it: find where the card lives in the loaded backend (another spelling, set code, promo or sibling set, the detail in variant/promoTypes/finish, a suffixed number, another language row, the vendor's own ids) or show the product is not the card it appears to be. Only if every search fails, confirm it, describe the row that ought to exist and list your searches. If refuted, give the concrete fix (layer, files, change).
Work in ${D}/an-${u.id}/challenge-${g.id.split('/').pop()}/wk (detached, removed after). Analysts' artifacts: ${res.artifacts_dir}.
Finding: ${JSON.stringify(g)}`
}

let units = ARGS.seed.units
if (!units) {
  phase('Analyze')
  log(`${unitsIn.length} analysis units, at most ${ARGS.concurrency} agents at once`)
  const analyzed = await pipeline(unitsIn,
    (u, _, i) => (ARGS.seed.analyses || {})[u.id] ? ARGS.seed.analyses[u.id] : run(i, analysisPrompt(u), { label: `analyze:${u.id}`, phase: 'Analyze', model: M.analyze, effort: 'high', schema: ANALYSIS }),
    async (res, u, i) => {
      if (!res) return null
      const gaps = (res.findings || []).filter(f => f.layer === 'datastore-gap')
      if (!gaps.length) return res
      const verdicts = await parallel(gaps.map(g => async () => (ARGS.seed.challenges || {})[g.id] ||
        run(i + 0.5, challengePrompt(u, res, g), { label: `challenge:${g.id}`, phase: 'Challenge gaps', model: M.challenge, effort: 'high', schema: GAPV })))
      for (const v of verdicts.filter(Boolean)) {
        const f = res.findings.find(x => x.id === v.finding_id)
        if (!f) continue
        f.gap_challenge = v
        if (v.refuted) {
          f.layer = v.revised_layer
          if (v.revised_fix) f.proposed_fix = v.revised_fix
          if (v.files_likely && v.files_likely.length) f.files_likely = v.files_likely
          f.actionable = true
        }
      }
      return res
    })
  units = analyzed.filter(Boolean)
  const missing = unitsIn.filter(u => !units.find(r => r.unit === u.id))
  if (missing.length) log(`analysis missing for: ${missing.map(u => u.id).join(', ')} (seed them to retry)`)
}

// ---------------- Plan ----------------
let plan = ARGS.seed.plan
if (!plan) {
  phase('Plan')
  plan = await run(0, `You are the PLANNER for an unattended go-mtgban audit (${ARGS.date}). Analysts replayed the latest CI runs${ARGS.seed.units ? '' : ' and site captures'} through origin/master; their findings are below (fuller notes in ${D}/an-<unit>/FINDINGS.md). Read the repo read-only (git -C ${R} show / grep origin/master) to check which files each fix touches. Produce the plan implementers execute: one PR per work item, independently reviewed, no human in the loop.
Goals, in order: land real cards that refuse or mis-price (at least ${ARGS.target} mapping per store:game), then reduce log noise (a correct refusal must not be logged: every vendor-noncard, correct-refusal or noise-only finding that prints lines gets a silent skip, folded into the item that owns its file, or an item of its own; defer one only with a reason. Never a duplicate-entry or aliasing line without its root cause, and never a whole refusal reason, since a real product that fails to match stays logged). Prefer the simplest fix that works: a table row or a direct id mapping over moving code around; restructure only where the flow is wrong or the code becomes clearly more readable. Where an upstream defect (datastore-gen, MTGJSON, Scryfall, the vendor) would simplify our code if fixed there, the item still lands our fix and also produces an upstream CSV report (say so in the item). A printing missing its TCGplayer id is the exception: the CSV to Scryfall is the whole fix. Tokens are out of scope${ARGS.sealed ? '; sealed items rank after card items, and id corrections go to repo non-mtg-sealed, one item per game at most (its daily sync commits to the same files, so keep each item quick to rebase)' : ' and so is sealed'}; new or unreleased sets and confirmed datastore gaps are reported, never worked around.${ARGS.priorities ? '\nThis run\'s priorities: ' + ARGS.priorities : ''}
Constraints:
- Every item names its repo (go-mtgban, non-mtg-sealed or datastore-gen); its files are paths in that repo, and one item never spans two.
- Items must be FILE-DISJOINT (PRs are never stacked and nobody merges during the run): no two items touch the same file, goldens and shared files included. Merge findings that share a file into one item and list each item's files exhaustively.
- Right layer per AGENTS.md; tables before code; Magic's golden corpus stays byte-identical.
- Shared matcher changes name the regression corpus that grades them per listing.
- Each item states expected before/after listings per store:game and exactly how the implementer proves it, reusing the analysts' harnesses.
- Defer weak evidence with a reason; do not invent work. Priority 1 = most listings or dollars restored at high-traffic vendors.
Also list the known limitations and the confirmed datastore gaps, for the report.

Analysis results JSON:
${JSON.stringify(units)}`, { label: 'plan', phase: 'Plan', model: M.plan, effort: 'high', schema: PLAN })
  if (!plan) return { units, plan: null }
  phase('Plan review')
  const revised = await run(0, `${COMMON}

You are the PLAN REVIEWER for this unattended go-mtgban audit (${ARGS.date}). A planner drafted the plan below from the analysts' findings (fuller notes in ${D}/an-<unit>/FINDINGS.md, harness outputs beside them). Check it against origin/master read-only (git -C ${R} show / grep origin/master), then return the REVISED plan in full: the same schema, every item you keep complete, plus review_disposition saying what you changed and why.
For every item: is the root cause real on origin/master today (not already fixed)? Is the layer right per AGENTS.md? Is it the simplest fix that works (an existing table to extend, an id already published to map directly)? Could it move listings it should not (a shared matcher rule reaching other vendors, a skip rule catching real cards)? Are its files exhaustive, and is it file-disjoint from every other item (merge items that share a file)? Is the verification concrete per listing? Does it break a rule below (a test per trivial table row, wording-bound tests, a hack for a new set, a papered-over gap, silencing a duplicate without its cause)? Does any correct refusal the analysts found still print a line after this plan? Add its silent skip.
Also pull back in any dropped or deferred finding that is actionable, cheap and well evidenced, and defer any item whose evidence is weak. Keep priority 1 for the most real cards restored at high-traffic vendors.

${RULES}

Draft plan JSON:
${JSON.stringify(plan)}

Analysis results JSON:
${JSON.stringify(units)}`, { label: 'plan-review', phase: 'Plan review', model: M.planReview, effort: 'high', schema: Object.assign({}, PLAN, { properties: Object.assign({}, PLAN.properties, { review_disposition: S }) }) })
  if (revised && revised.items) { log(`plan review: ${revised.items.length} items (draft had ${plan.items.length}); ${(revised.review_disposition || '').slice(0, 300)}`); plan = revised }
  else log('plan review returned nothing usable; keeping the draft plan')
}
if (ARGS.stopAfterPlan) return { units, plan }

const byId = {}
for (const u of units) for (const f of (u.findings || [])) byId[f.id] = Object.assign({}, f, { unit: u.unit, artifacts_dir: u.artifacts_dir })
const findingsFor = it => (it.finding_ids || []).map(id => byId[id]).filter(Boolean)
let items = (plan.items || []).slice().sort((a, b) => a.priority - b.priority)
if (ARGS.only) items = items.filter(it => ARGS.only.includes(it.id))
log(`plan: ${items.length} work items, ${(plan.deferred || []).length} deferred`)

// ---------------- Implement -> Review -> PR -> Follow-up ----------------
const repoOf = it => it.repo || 'go-mtgban'
const checkout = it => `${SRC}/${repoOf(it)}`
const branch = it => `${TAG}-${it.id}`
const wk = it => `${SCRATCH}/worktrees/${repoOf(it)}/${branch(it)}`

async function reviewLoop(it, impl, i) {
  let round = 1
  let review = await run(3000 + i, reviewPrompt(it, impl, round), { label: `review1:${it.id}`, phase: 'Review', model: M.review, effort: 'high', schema: REVIEW })
  while (ok(review, 'verdict', 'changes_required') && round < ARGS.maxReviewRounds) {
    const fixed = await run(3000 + i, `${COMMON}

${RULES}

You are the IMPLEMENTER addressing review round ${round} on "${it.id}". Worktree ${impl.worktree}, branch ${impl.branch}.
Work item: ${JSON.stringify(it)}
Your previous record: ${JSON.stringify(impl)}
Review: ${JSON.stringify(review)}
Fetch and rebase onto a fresh origin/master first. Fix every blocker; take the nits you agree with and say which you skipped and why. Re-measure, re-gate, fold fixups into the thematic commit they belong to (every commit still builds alone, every message still matches its diff). Do NOT push. Return the full updated record.`, { label: `fix${round}:${it.id}`, phase: 'Implement', model: M.implement, schema: IMPL })
    if (!ok(fixed, 'status', 'done')) return { impl: fixed || impl, review, rounds: round }
    impl = fixed
    round++
    review = await run(3000 + i, reviewPrompt(it, impl, round), { label: `review${round}:${it.id}`, phase: 'Review', model: M.review, effort: 'high', schema: REVIEW })
  }
  return { impl, review, rounds: round }
}

function reviewPrompt(it, impl, round) {
  return `${COMMON}

${RULES}

You are the independent REVIEWER (round ${round} of at most ${ARGS.maxReviewRounds}) for "${it.id}". Be hostile: assume the change is wrong until the evidence shows otherwise.
Work item: ${JSON.stringify(it)}
Implementer's record: ${JSON.stringify(impl)}
Do not touch ${impl.worktree}. Make your own detached worktree at its tip (${D}/rv-${it.id}-${round}) and remove it when done.
Check: the problem is real and fixed at its root cause in the right layer; re-run the production-path replay yourself and confirm before/after per listing (every lost or moved listing a named correction); shared matcher code has its regression corpus and git diff origin/master -- matcher/magic/testdata is empty; no hack for a new set, no papered-over gap, no silent drop of real cards; every rule above; each commit builds alone and its message matches its own diff; the branch sits on a recent origin/master; the files stay within the item.
Verdict: approve, changes_required (concrete blockers only, not preferences) or reject (the approach is wrong).`
}

function prPrompt(it, impl, review) {
  const bot = ARGS.botReview
    ? `4. Wait for CI (gh pr checks <N> --watch) and for the automatic review: a PR review whose user.login contains "${ARGS.botReview}" on the pushed tip (gh api repos/mtgban/${repoOf(it)}/pulls/<N>/reviews), up to 60 minutes. If none arrives, say so and continue on CI alone. Save its body to ${D}/${it.id}/review-1.md and return its blockers and nits verbatim.`
    : `4. Wait for CI only (gh pr checks <N> --watch).`
  return `${COMMON}

You are the PR stage for "${it.id}". Worktree ${impl.worktree}, branch ${impl.branch}. It passed independent review: ${JSON.stringify(review.summary)}
Implementation record: ${JSON.stringify(impl)}
1. Check for an existing PR (gh pr list --repo mtgban/${repoOf(it)} --head ${impl.branch} --state all).
2. Fetch; if origin/master moved, rebase onto it and re-run the gate's build, vet, lint and the touched packages' tests (${HEAVY}). Say in notes if an open PR touches the same files.
3. Push the branch: ${HTTPS} push --no-verify https://github.com/mtgban/${repoOf(it)}.git ${impl.branch}:refs/heads/${impl.branch} (only this feature branch, never master), then gh pr create --repo mtgban/${repoOf(it)} --base master --head ${impl.branch} with a short "<area>: <summary>" title and a concise body (Problem with vendor examples, Root cause, Fix, Before -> after per store:game, Verification saying what was run and its result, never a local path: a reader on GitHub cannot open one, so link a wiki page instead, Residue) ending with: 🤖 Generated with [Claude Code](https://claude.com/claude-code)
${bot}
5. If the item measured per-listing moves worth keeping (a table of gained/moved rows), publish it as a wiki page and link it from the PR body instead of pasting it: write the markdown with Bash under ${D}/wiki/, then python3 ${TOOLS}/post_wiki.py <file> <Page-Name> <N> "${ARGS.date} sweep", then commit and push the wiki clone (${SCRATCH}/wiki/go-mtgban.wiki, git pull --rebase first) through /usr/bin/lockf -k ${SCRATCH}/ci-sweep/wiki.lock over HTTPS (git -c credential.helper= -c 'credential.helper=!gh auth git-credential' push https://github.com/mtgban/go-mtgban.wiki.git HEAD:master), as the evidence's only home; confirm git status -sb shows nothing ahead before you return.
6. Change no code in this stage. Do not enable auto-merge. Check gh api repos/mtgban/${repoOf(it)}/pulls/<N> --jq '{mergeable, rebaseable}' after the push. Return the PR number, url, tip, ci_green and failing checks.`
}

function followPrompt(it, impl, pr, round) {
  return `${COMMON}

${RULES}

You are the FOLLOW-UP (external review round ${round} of at most ${ARGS.maxBotRounds}) for PR #${pr.pr_number} (${pr.url}), "${it.id}". Worktree ${impl.worktree}, branch ${impl.branch}. PR record: ${JSON.stringify(pr)}
1. Confirm the PR is still open (gh pr view --json state,mergedAt) before pushing anything. If it merged, push nothing and return pushed=false.
2. Read the latest automatic review in full (gh api repos/mtgban/${repoOf(it)}/pulls/${pr.pr_number}/reviews and .../comments). Fix every CI failure (gh run view <run> --log-failed; re-run a flake with gh run rerun --failed) and every bot blocker. Take the nits that fix correctness, pin real behaviour or correct a factual error in a commit or the PR text; skip the ones that conflict with the rules (a test per trivial table row, wording-bound tests, long comments) or widen scope, with a reason each. Check every claim against the data before acting on it: reviewers are sometimes factually wrong.
3. If origin/master moved, rebase the branch's own commits onto it (never merge master in). Re-verify, fold fixups into their thematic commits, check once more that the PR is open, push with --force-with-lease=${impl.branch}:<the remote sha you read> --no-verify over HTTPS (${HTTPS} push ... https://github.com/mtgban/${repoOf(it)}.git), update the PR body if numbers changed, then check gh api repos/mtgban/${repoOf(it)}/pulls/${pr.pr_number} --jq '{mergeable, rebaseable}' (both must be true) and wait for CI (gh pr checks <N> --watch).${ARGS.botReview ? ` Then wait up to 30 minutes for a new review whose user.login contains "${ARGS.botReview}" on the pushed tip; save it to ${D}/${it.id}/review-${round + 1}.md and return its blockers and nits verbatim as new_bot_blockers / new_bot_nits (empty if it approved without them or never came).` : ''}
4. Answer EVERY review thread and bot nit on the PR: reply on the thread saying what you fixed (with the commit) or why you left it, then resolve the thread (gh api graphql resolveReviewThread). No nit goes unanswered. If you cannot post replies (permission), say so in notes rather than claiming you replied.
5. If nothing is worth changing in code, change nothing, still answer every thread, and return pushed=false. Return what you addressed and skipped, and the final CI state.`
}

phase('Implement')
const results = await pipeline(items,
  (it, _, i) => {
    const s = (ARGS.seed.items || {})[it.id]
    if (s && s.impl) return s.impl
    return run(4000 + i, `${COMMON}

${RULES}

You are the IMPLEMENTER for work item "${it.id}" (priority ${it.priority}).
Work item: ${JSON.stringify(it)}
Findings it covers (the analysts' harnesses in their artifacts dirs can be reused): ${JSON.stringify(findingsFor(it))}
Other items run in parallel and become separate PRs: stay inside this item's files unless the evidence forces otherwise (then say so).
The item's repository is mtgban/${repoOf(it)} (checkout ${checkout(it)}, read-only). Create worktree ${wk(it)} on a new branch ${branch(it)} from its fresh refs/remotes/origin/master (git -C ${checkout(it)} worktree add); ${repoOf(it) === 'go-mtgban' ? 'cp ' + ENV + ' into it as .env;' : 'use that repository\'s own gates (its README and ci.yml) in place of the go-mtgban ones;'} reproduce with the production-path replay (baseline under ${D}/${it.id}/); implement; replay again and diff per listing; run the regression corpus if shared matcher code changed; gate; commit by theme; commit as soon as it builds. Do NOT push.
If the evidence turns out wrong, return no_change_needed or blocked with the evidence instead of forcing a change.`, { label: `impl:${it.id}`, phase: 'Implement', model: M.implement, schema: IMPL })
  },
  async (impl, it, i) => {
    const s = (ARGS.seed.items || {})[it.id]
    if (s && s.review && ok(s.review, 'verdict', 'approve')) return { item: it, impl, review: s.review, stage: 'review' }
    if (!ok(impl, 'status', 'done')) return { item: it, impl, stage: 'impl' }
    const r = await reviewLoop(it, impl, i)
    if (ok(r.review, 'verdict', 'changes_required')) log(`${it.id}: still blocked after ${r.rounds} review rounds - left for the main loop`)
    return Object.assign({ item: it, stage: 'review' }, r)
  },
  async (r, it, i) => {
    if (!ok(r.review, 'verdict', 'approve')) return r
    const s = (ARGS.seed.items || {})[it.id]
    const pr = s && s.pr ? s.pr : await run(2000 + i, prPrompt(it, r.impl, r.review), { label: `pr:${it.id}`, phase: 'PR', model: M.pr, schema: PRS })
    return Object.assign({}, r, { pr, stage: 'pr' })
  },
  async (r, it, i) => {
    if (!r.pr || !r.pr.pr_number) return r
    let pr = r.pr, follow = null
    for (let round = 1; round <= ARGS.maxBotRounds; round++) {
      // nits are taken once; later rounds only chase blockers and red CI
      const nits = round <= 2 ? (pr.bot_nits || []).length : 0
      if (pr.ci_green && !(pr.bot_blockers || []).length && !nits) break
      const f = await run(1000 + i, followPrompt(it, r.impl, pr, round), { label: `follow${round}:${it.id}`, phase: 'Follow-up', model: M.follow, effort: 'high', schema: FOLLOW })
      if (!f) break
      follow = f
      if (!f.pushed) break
      pr = Object.assign({}, pr, { ci_green: f.ci_green !== false, failing_checks: [], bot_blockers: f.new_bot_blockers || [], bot_nits: f.new_bot_nits || [] })
    }
    return Object.assign({}, r, { follow, stage: 'done' })
  })
const done = results.filter(Boolean)

// ---------------- Report ----------------
phase('Report')
log('pipeline done; writing report')
const summary = done.map(r => ({
  id: r.item.id, repo: repoOf(r.item), title: r.item.title, targets: r.item.targets, stage: r.stage,
  impl: r.impl ? { status: r.impl.status, branch: r.impl.branch, before: r.impl.before, after: r.impl.after } : null,
  review: r.review ? { verdict: r.review.verdict, blockers: r.review.blockers } : null, rounds: r.rounds,
  pr: r.pr ? { number: r.pr.pr_number, url: r.pr.url, ci_green: r.pr.ci_green } : null,
  follow: r.follow ? { ci_green: r.follow.ci_green, remaining: r.follow.remaining_blockers } : null,
}))
const report = await run(0, `${COMMON}

You are the REPORT stage. Write ${D}/REPORT.md per the method's report step: per store:game mapping % before (the analysts' measured figure) and after (projected from the items' replays; mark projections), a per-game roll-up, a one-line reason for every target left under 99%, the merged/open PRs, items stopped before a PR and why, the known limitations, the confirmed datastore gaps (with example listings) and every upstream CSV report under ${D}/upstream/ (who it is for, rows, what it would simplify). Say what each number counts. Then return the markdown.
Analysis targets: ${JSON.stringify(units.map(u => ({ unit: u.unit, targets: u.targets })))}
Plan limitations and gaps: ${JSON.stringify({ known_limitations: plan.known_limitations, gaps: plan.gaps, deferred: plan.deferred })}
Items: ${JSON.stringify(summary)}`, { label: 'report', phase: 'Report', model: M.report })

return { plan: { items: items.length, deferred: (plan.deferred || []).length }, items: summary, report }
