#!/usr/bin/env python3
# build_seeded.py <sweep-dir> <plan.json> <out.js> [items.json]
# Embeds {units, plan[, items]} as the default seed of a copy of
# noise-sweep.js, so a seeded run needs no 500KB args. Units are slimmed to
# the findings the plan references, keeping the script under 512KB. <out.js>
# must sit in the session's working directory for the Workflow tool.
import json, os, sys

D = sys.argv[1]
SRC = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'noise-sweep.js')
plan = json.load(open(sys.argv[2]))
plan.pop('codex_disposition', None)
ref = {f for it in plan['items'] for f in it.get('finding_ids', [])}
units = [{'unit': u['unit'], 'artifacts_dir': u['artifacts_dir'],
          'targets': [{k: t.get(k) for k in ('game', 'target', 'mapping_pct', 'projected_mapping_pct', 'refusal_lines')} for t in u['targets']],
          'findings': [f for f in u['findings'] if f['id'] in ref]}
         for u in json.load(open(D + '/units.json'))]
seed = {'units': units, 'plan': plan}
if len(sys.argv) > 4:
    seed['items'] = json.load(open(sys.argv[4]))

lines = open(SRC).read().split('\n')
end = next(i for i, l in enumerate(lines) if l == '}')  # end of meta
lines.insert(end + 1, 'const EMBEDDED_SEED = ' + json.dumps(seed) + '\n')
src = '\n'.join(lines).replace("  seed: {},", "  seed: EMBEDDED_SEED,", 1)
assert 'seed: EMBEDDED_SEED' in src
assert len(src) < 524288, f'{len(src)} bytes: over the Workflow limit'
open(sys.argv[3], 'w').write(src)
print('items', len(plan['items']), 'bytes', len(src))
