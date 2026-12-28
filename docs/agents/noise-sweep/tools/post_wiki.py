#!/usr/bin/env python3
"""post_wiki.py <src.md> <PageName> <pr> <section>

Copies an evidence file into the go-mtgban wiki clone as <PageName>.md,
with a line linking the PR it was evidence for, and lists it on Home.md under
the section heading. Commit and push are left to the caller.
"""
import os, re, sys

SCRATCH = os.environ.get('MTGBAN_SCRATCH') or os.path.expanduser('~/src/claude-scratchpad')
WIKI = SCRATCH + '/wiki/go-mtgban.wiki'
src, page, pr, section = sys.argv[1:5]

body = open(src).read()
if re.search(r'/Users/|claude-scratchpad|\u2014', body):
    sys.exit(f'{src}: local path or em dash, fix by hand first')
lines = body.split('\n')
title = lines[0].lstrip('# ').strip()
note = f'_Evidence for [mtgban/go-mtgban#{pr}](https://github.com/mtgban/go-mtgban/pull/{pr}), measured in the {section}._\n'
open(f'{WIKI}/{page}.md', 'w').write('\n'.join([lines[0], '', note] + lines[1:]))

home = open(f'{WIKI}/Home.md').read()
entry = f'- [[{title}|{page}]] (mtgban/go-mtgban#{pr})'
if f'|{page}]]' not in home:
    # match the heading line alone: once an entry sits under it, the heading
    # is no longer followed by a blank line, and a second copy would be added
    head = f'## {section}\n'
    if head not in home:
        home = home.rstrip('\n') + '\n\n' + head + '\n'
    i = home.index(head) + len(head)
    if home.startswith('\n', i):
        i += 1
    j = home.find('\n\n', i)
    j = len(home.rstrip('\n')) if j < 0 else j
    home = home[:j].rstrip('\n') + '\n' + entry + home[j:]
    open(f'{WIKI}/Home.md', 'w').write(home.rstrip('\n') + '\n')
print(page, '<-', title)
