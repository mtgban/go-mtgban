#!/usr/bin/env python3
"""ci_delta.py BEFORE_LOGDIR [AFTER_LOGDIR]

Per target, from `gh run view --log` dumps named <game>--<target>.log:
  map%    the run's own tally, where the scraper prints one
          (Cardmarket: "Walked W products, R of which named no printing of
           ours" + "F of those were products of a catalog we do not carry"
           -> (W-R)/(W-F); exact only from 475a95879 on)
  retail  bantool's "Found N retail results" (distinct uuids, summed over
          sub-sellers)
  buylist bantool's "... and M buylist results" (same, buylist side)
  lines   refusal lines

Retail and buylist are graded separately: a rise on one side can hide a fall
on the other. A fall of more than 2% on EITHER side is flagged; a rise proves
nothing on its own (inventory churns) and still needs the replay to grade.
"""
import os, re, sys, glob

FOUND = re.compile(r'Found (\d+) retail results and (\d+) buylist results')
WALKED = re.compile(r'Walked (\d+) products, (\d+) of which named no printing of ours')
FOREIGN = re.compile(r'(\d+) of those were products of a catalog we do not carry')
REFUSAL = re.compile(r'unknown card name|unknown variant|unknown edition|aliasing detected|'
                     r'duplicate entry|no printing for|product id \d+ returned')


def read(path):
    retail, buylist, lines, w, r, f = None, None, 0, 0, 0, 0
    for raw in open(path, errors='replace'):
        if m := FOUND.search(raw):
            retail, buylist = int(m.group(1)), int(m.group(2))
        elif m := WALKED.search(raw):
            w, r = w + int(m.group(1)), r + int(m.group(2))
        elif m := FOREIGN.search(raw):
            f += int(m.group(1))
        elif REFUSAL.search(raw):
            lines += 1
    pct = '%.2f' % (100.0 * (w - r) / (w - f)) if w > f else '-'
    return pct, retail, buylist, lines


def main(dirs):
    runs = [{os.path.basename(p)[:-4]: read(p) for p in glob.glob(os.path.join(d, '*--*.log'))} for d in dirs]
    hdr = ''.join('  %7s %8s %8s %6s' % ('map%', 'retail', 'buylist', 'lines') for _ in dirs)
    print('%-14s %-32s%s' % ('game', 'target', hdr))
    for name in sorted(runs[-1]):
        if any(name not in r for r in runs):
            continue
        game, target = name.split('--', 1)
        cols = ''.join('  %7s %8s %8s %6d' % r[name] for r in runs)
        flag = ''
        if len(runs) == 2:
            (_, r0, b0, _), (_, r1, b1, _) = runs[0][name], runs[1][name]
            fell = (r0 is not None and r1 is not None and r1 < 0.98 * r0) or \
                   (b0 is not None and b1 is not None and b1 < 0.98 * b0)
            if fell:
                flag = '  <-- fewer landed ids'
        print('%-14s %-32s%s%s' % (game, target, cols, flag))


if __name__ == '__main__':
    main(sys.argv[1:])
