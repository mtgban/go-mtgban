#!/usr/bin/env python3
"""strip_docs.py <worktree> [--apply]

Rebuilds the branch's own commits (merge-base with origin/master .. HEAD)
without the docs/ files the branch adds, dropping commits left empty and the
sentences in commit messages that point at a removed file. Dry run by default:
prints the message diffs and any code that still names a removed file.
"""
import os, re, subprocess, sys, tempfile, textwrap, difflib

wk = sys.argv[1]
apply = '--apply' in sys.argv
D = os.environ.get('SWEEP_DIR') or sys.exit('set SWEEP_DIR to the dated sweep directory')


def git(*a, env=None, inp=None, raw=False):
    r = subprocess.run(['git', '-C', wk, *a], capture_output=True, text=True, env=env, input=inp)
    if r.returncode:
        sys.exit('git %s: %s' % (' '.join(a), r.stderr))
    return r.stdout if raw else r.stdout.strip()


# --edits FILE: JSON {path: [[old, new], ...]} applied to every rebuilt tree
edits = {}
if '--edits' in sys.argv:
    import json
    edits = json.load(open(sys.argv[sys.argv.index('--edits') + 1]))


base = git('merge-base', 'origin/master', 'HEAD')
removed = [f for f in git('diff', '--name-only', '--diff-filter=A', base, 'HEAD', '--', 'docs/').split('\n') if f]
if not removed:
    print('nothing to strip'); sys.exit(0)
print('remove:', removed)
names = [os.path.basename(f) for f in removed]


def strip_msg(msg):
    out = []
    for para in msg.split('\n\n'):
        if not any(n in para for n in names):
            out.append(para); continue
        lines = para.split('\n')
        if lines[0].startswith(('- ', '* ')) or len(lines) == 1 and not any(n in lines[0] for n in names):
            out.append('\n'.join(l for l in lines if not any(n in l for n in names))); continue
        text = ' '.join(l.strip() for l in lines)
        sents = re.split(r'(?<=[.:])\s+(?=[A-Z0-9(`]|docs/)', text)
        keep = []
        for s in sents:
            if not any(n in s for n in names):
                keep.append(s); continue
            parts = [x for x in s.split('; ') if not any(n in x for n in names)]
            if parts and len(parts) < len(s.split('; ')):
                keep.append('; '.join(parts).rstrip('.;') + '.')
        if keep:
            out.append(textwrap.fill(' '.join(keep), 72))
    return '\n\n'.join(p for p in out if p.strip()).strip() + '\n'


commits = git('rev-list', '--reverse', f'{base}..HEAD').split('\n')
parent = base
idx = tempfile.mktemp()
for c in commits:
    env = dict(os.environ, GIT_INDEX_FILE=idx)
    git('read-tree', c, env=env)
    git('update-index', '--force-remove', *removed, env=env)
    for path, reps in edits.items():
        ls = git('ls-files', '-s', path, env=env)
        if not ls:
            continue
        mode, sha = ls.split()[0], ls.split()[1]
        body = git('cat-file', 'blob', sha, raw=True)
        for old, new in reps:
            body = body.replace(old, new)
        nsha = git('hash-object', '-w', '--stdin', inp=body)
        git('update-index', '--cacheinfo', f'{mode},{nsha},{path}', env=env)
    tree = git('write-tree', env=env)
    subj = git('log', '-1', '--format=%h %s', c)
    if tree == git('rev-parse', parent + '^{tree}'):
        print('DROP (empty):', subj); continue
    msg = git('log', '-1', '--format=%B', c) + '\n'
    new = strip_msg(msg)
    if new.strip() != msg.strip():
        print('MSG', subj)
        sys.stdout.writelines(difflib.unified_diff(msg.splitlines(True), new.splitlines(True), n=0))
    if any(n in new for n in names):
        print('  !! message still names a removed file')
    a = git('log', '-1', '--format=%an%n%ae%n%ad', '--date=raw', c).split('\n')
    cenv = dict(os.environ, GIT_AUTHOR_NAME=a[0], GIT_AUTHOR_EMAIL=a[1], GIT_AUTHOR_DATE=a[2])
    parent = git('commit-tree', tree, '-p', parent, '-F', '-', env=cenv, inp=new)
os.unlink(idx)

for n in names:
    hits = subprocess.run(['git', '-C', wk, 'grep', '-n', n, parent, '--', ':!docs/'], capture_output=True, text=True).stdout
    if hits:
        print('!! still referenced:\n' + hits)
print('new tip', parent)
if apply:
    if git('status', '--porcelain', '--untracked-files=no'):
        sys.exit('worktree dirty; not resetting')
    keep = os.path.join(D, 'docs-removed', os.path.basename(wk.rstrip('/')))
    os.makedirs(keep, exist_ok=True)
    for f in removed:
        open(os.path.join(keep, os.path.basename(f)), 'w').write(git('show', f'HEAD:{f}', raw=True))
    git('reset', '-q', '--hard', parent)
    print('applied; copies in', keep)
