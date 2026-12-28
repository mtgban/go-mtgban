#!/usr/bin/env python3
# parse.py <dir> - classify each <dir>/logs/*.log's refusal lines into
# <dir>/incidents/*.jsonl and <dir>/summary.tsv, and print a ranking.
# 'shapes' counts normalized message shapes (quotes -> Q, digits -> N), not
# listings or refusal lines.
import re, sys, json, os, glob
from collections import Counter, defaultdict

D = sys.argv[1] if len(sys.argv) > 1 else sys.exit('usage: parse.py <dir>')
os.makedirs(D + '/incidents', exist_ok=True)
MSG = re.compile(r'^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} (.*)$')
TAG = re.compile(r'^\[([A-Za-z0-9_]+)\](\([A-Za-z ]+\))?\s?(.*)$')
HEADS = [('unknown_name', r'unknown card name'), ('unknown_variant', r'unknown variant'),
 ('unknown_edition', r'unknown edition'), ('unknown_finish', r'unknown finish'),
 ('unknown_condition', r'unknown condition|unsupported .+ condition'), ('unknown_other', r'\bunknown (set|rarity|language|game|product|number|type|sku|card\b)'),
 ('aliasing', r'aliasing detected'), ('no_printing', r'no printing for'), ('duplicate', r'duplicate entry'),
 ('invalid', r'\binvalid\b'), ('unsupported', r'unsupported'), ('not_found', r'not found'),
 ('empty', r'\bempty\b'), ('mismatch', r'mismatch|does not match|do not match'),
 ('error', r'\berror\b|\bfailed\b|\bpanic\b|\bfatal\b|status code|timeout|EOF')]
PROGRESS = re.compile(r'^(Querying|Processing|Processed|Found \d|cardSet \d+ page|page \d+ (found|of)|Total pages|Configured with|loading |Writing|uploading|Completed|Received .* rate|Walked|Retriev|Fetch|Loading|Loaded|Download|Scrap|Start|Finish|Done|Saved|Skipping|Using|Pars|Reading|Read \d|Got \d|Total|Request|Sleep|Retry|Waiting|Queue|Page \d|Set \d|Categor|Crawl|Index|Pulled|Import|Build|Built|Cache|Elapsed|took:|bantool version|Workers running|No retail|Resolved|Matched|Publish|Sending|Sent|Uploading|Checking|Collect|Merging|Merged|Sorting|Dedup|Filter|Expanding|Expanded|Running|Ran |Adding|Added|Registering|Detected|Preparing|Prepared|Warming|Opened|Closing|Closed)', re.I)
CONTEXT = re.compile(r'^(- |-> |-key:|-new:|-old:|"|\{|&\{|https?://|preprocessed:|original:|card:|title:|name:|listing:|product:|blueprint|\s+https?://|\t)')
PIDRET = re.compile(r'^product id \d+ returned (.*)$')


def kind_of(msg):
    for k, rx in HEADS:
        if re.search(rx, msg):
            return k
    return None


def norm(s):
    return re.sub(r'\d+', 'N', re.sub(r'"[^"]*"', 'Q', s))


summary = Counter(); shapes = defaultdict(set); other = Counter(); other_ex = {}
for path in sorted(glob.glob(D + '/logs/*.log')):
    gt = os.path.basename(path)[:-4]; game, target = gt.split('--', 1)
    inc = []; cur = None; pending = []
    for raw in open(path, errors='replace'):
        parts = raw.rstrip('\n').split('\t')
        if len(parts) < 3:
            continue
        text = re.sub(r'^[0-9T:.Z-]+ ', '', parts[2])
        m = MSG.match(text)
        if not m:
            # a continuation of a multi-line message: no bantool timestamp, no tag
            if cur is not None and text.strip():
                cur['ctx'].append(text.rstrip())
            continue
        msg = m.group(1); tag = 'bantool'; body = msg
        t = TAG.match(msg)
        if t:
            tag = t.group(1) + (t.group(2) or ''); body = t.group(3)
        pr = PIDRET.match(body)
        if pr:
            body = pr.group(1)
        k = kind_of(body)
        if k and not CONTEXT.match(body):
            pre = [b for (tg, b) in pending if tg == tag]; pending = []
            if cur and cur['kind'] == k and cur['tag'] == tag and not cur['ctx'] and pr is None and cur.get('pid'):
                continue  # bare repeat of a 'product id N returned X' head
            cur = {'tag': tag, 'kind': k, 'head': body, 'ctx': pre, 'pid': bool(pr)}; inc.append(cur); continue
        if PROGRESS.match(body):
            cur = None; pending = []; continue
        if cur and cur['tag'] == tag:
            cur['ctx'].append(body); continue
        if tag != 'bantool' and (CONTEXT.match(body) or body.startswith('"') or '|' in body):
            pending.append((tag, body)); pending = pending[-6:]; continue
        if CONTEXT.match(body) or tag == 'bantool':
            other[(tag, norm(body))] += 1; other_ex.setdefault((tag, norm(body)), body); continue
        other[(tag, norm(body))] += 1; other_ex.setdefault((tag, norm(body)), body); cur = None
    with open(f'{D}/incidents/{gt}.jsonl', 'w') as f:
        for i in inc:
            key = (i['tag'], i['kind'], norm(i['head']), norm(i['ctx'][0]) if i['ctx'] else '')
            summary[(game, target, i['tag'], i['kind'])] += 1; shapes[(game, target, i['tag'], i['kind'])].add(key)
            f.write(json.dumps({k: v for k, v in i.items() if k != 'pid'}, ensure_ascii=False) + '\n')
with open(D + '/summary.tsv', 'w') as f:
    f.write('game\ttarget\ttag\tkind\ttotal\tshapes\n')
    for k, v in sorted(summary.items(), key=lambda kv: -kv[1]):
        f.write('\t'.join(k) + f'\t{v}\t{len(shapes[k])}\n')
with open(D + '/other-shapes.txt', 'w') as f:
    for (tag, shape), n in other.most_common(200):
        f.write(f'{n:6} [{tag}] {shape[:110]}  e.g. {other_ex[(tag, shape)][:90]}\n')
tot = defaultdict(int); dis = defaultdict(int)
for (g, t, tag, k), v in summary.items():
    tot[(g, t)] += v; dis[(g, t)] += len(shapes[(g, t, tag, k)])
print(f"{'game':14} {'target':30} {'total':>7} {'shapes':>8}")
for (g, t), v in sorted(tot.items(), key=lambda kv: -kv[1]):
    print(f"{g:14} {t:30} {v:7} {dis[(g, t)]:8}")
print(f"\nunclassified line shapes: {sum(other.values())} lines, {len(other)} shapes  -> other-shapes.txt")
