#!/usr/bin/env python3
"""embed_seed.py ORCHESTRATOR SEED.json OUT.js - write a copy of the
orchestrator with {unitsIn, analyses, challenges} built in, for a run that
continues a crashed one (args stay small; the script limit is 512 KB)."""
import json, sys
src, seed, out = sys.argv[1:]
s = open(src).read()
d = json.load(open(seed))
mark = "}, args || {})\n"
assert s.count(mark) == 1
blob = json.dumps({"units": d["unitsIn"], "seed": {k: d[k] for k in ("analyses", "challenges")}}, ensure_ascii=True)
s = s.replace(mark, mark + "const EMBED = " + blob + "\nif (!ARGS.units) ARGS.units = EMBED.units\nARGS.seed = Object.assign({}, EMBED.seed, ARGS.seed)\n")
assert len(s) < 512 * 1024, len(s)
open(out, "w").write(s)
print(out, len(s), "bytes")
