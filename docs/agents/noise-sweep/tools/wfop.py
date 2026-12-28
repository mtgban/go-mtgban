#!/usr/bin/env python3
# wfop.py <journal.jsonl> [seen] - print what a Workflow run's journal shows
# is still running, and what has newly finished since the `seen`th result.
import json, sys

J = sys.argv[1] if len(sys.argv) > 1 else sys.exit('usage: wfop.py <journal.jsonl> [seen]')
seen = int(sys.argv[2]) if len(sys.argv) > 2 else 0
lab = {}; res = {}; order = []
for l in open(J):
    r = json.loads(l)
    if r['type'] == 'started':
        lab[r['key']] = r.get('label', r['key']); order.append(r['key'])
    if r['type'] == 'result':
        res[r['key']] = r.get('result')
print('running:', [lab[k] for k in order if k not in res])
n = 0
for k in order:
    if k in res:
        n += 1
        if n <= seen:
            continue
        v = res[k]
        if isinstance(v, dict):
            print(n, lab[k], '->', v.get('status') or v.get('verdict') or v.get('pr_number') or (v.get('final_review_state') or '')[:50] or v.get('unit'), v.get('url') or '', '|', (v.get('notes') or v.get('summary') or v.get('rationale') or '')[:170].replace('\n', ' '))
        else:
            print(n, lab[k], '->', v)
