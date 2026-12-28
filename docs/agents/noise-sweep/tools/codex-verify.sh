#!/bin/bash
# codex-verify.sh <sweep-dir> - has Codex check run 1's plan against
# origin/master, read-only. Needs <dir>/plan.json and <dir>/units.json.
# Writes <dir>/codex-plan-review.md. Takes 10-30 minutes: run it in the
# background. A Fable agent then revises the plan against the review.
set -euo pipefail
D=${1:?usage: codex-verify.sh <sweep-dir>}
R=${GO_MTGBAN:-$HOME/src/go-mtgban}
here=$(cd "$(dirname "$0")" && pwd)
H='credential.helper=!gh auth git-credential'
git -C "$R" -c credential.helper= -c "$H" fetch -q https://github.com/mtgban/go-mtgban.git '+refs/heads/master:refs/remotes/origin/master'
git -C "$R" worktree add -q --detach "$D/codex-wk" origin/master
SWEEP_DIR=$D envsubst '$SWEEP_DIR' < "$here/codex-verify-prompt.md" > "$D/codex-verify-prompt.md"
codex exec -s read-only -C "$D/codex-wk" --add-dir "$D" \
  -o "$D/codex-plan-review.md" - < "$D/codex-verify-prompt.md" > "$D/codex-run.log" 2>&1
git -C "$R" worktree remove "$D/codex-wk"
wc -l "$D/codex-plan-review.md"
