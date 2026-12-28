#!/usr/bin/env python3
"""heavy_audit.py <workflow transcript dir> - list agent shell commands that
build or test Go, run a compiled harness, or load the raw Magic files without
heavy.sh. Prints 'heavy N raw M', then each raw one."""
import glob, json, re, sys
GO = re.compile(r'(?:^|[\s;&|(])(?:go (?:test|build|run|vet|install)\b|\S+\.(?:test|bin) -\S|\S*staticcheck\b|\S*scripts/lint\.sh)')
BIG = re.compile(r'(?:json\.load|jq )[^\n]*(?:allprintings5|magic-tcgplayer-catalog)', re.I)
heavy, raw = 0, []
for f in glob.glob(sys.argv[1] + '/agent-*.jsonl'):
    for line in open(f, errors='replace'):
        try:
            o = json.loads(line)
        except ValueError:
            continue
        content = (o.get('message') or {}).get('content')
        for b in content if isinstance(content, list) else []:
            if b.get('type') != 'tool_use' or b.get('name') != 'Bash':
                continue
            cmd = b['input'].get('command', '')
            heavy += len(re.findall(r'heavy\.sh["\s]|\$\{?H(?:EAVY)?\}?["\s]', cmd))
            # heredoc bodies are files being written, not commands being run
            body = re.sub(r"<<-?\s*['\"]?(\w+)['\"]?.*?\n\1\b", '', cmd, flags=re.S)
            for part in re.split(r'\n|;|&&|\|\|', body):
                if (GO.search(part) or BIG.search(part)) and not re.search(r'heavy\.sh|\$\{?H(EAVY)?\}?["\s]|^\s*(echo|grep|#|git|rg|sed|ls)', part):
                    raw.append((o.get('timestamp', '')[11:19], f[-13:-6], part.strip()[:170]))
print('heavy', heavy, 'raw', len(raw))
for r in sorted(raw):
    print(*r)
