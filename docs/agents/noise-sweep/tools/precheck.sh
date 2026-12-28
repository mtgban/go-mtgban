#!/bin/sh
# Pre-review lint over a branch's own diff and messages. Prints findings and
# never fails; the reader decides. usage: precheck.sh [repo] [tip] [upstream]
repo=${1:-.}; tip=${2:-HEAD}; up=${3:-origin/master}
base=$(git -C "$repo" merge-base "$up" "$tip")
d() { git -C "$repo" diff -U0 "$base" "$tip" -- '*.go'; }
echo "== behind $up: $(git -C "$repo" rev-list --count "$tip..$up")"
echo "== if-init calling a function and testing a derived value (split it)"
d | grep -nE '^\+[[:space:]]*(\} else )?if [^;{]*:= *[^;{]*\(' \
  | grep -vE ';[[:space:]]*(ok|found|[A-Za-z]*[eE]rr[[:space:]]*[!=]=[[:space:]]*nil)[[:space:]]*\{[[:space:]]*$'
echo "== indented comments of 4+ added lines (in-function or table)"
d | awk '/^\+\t+\/\//{n++; if(n==4) print "  near: " $0; next} {n=0}'
echo "== scratch paths in added lines"
d | grep -nE '^\+.*(claude-scratchpad|/private/tmp|zz_[a-z]+_test|an[0-9]?-[a-z-]+/)'
echo "== commit messages"
for c in $(git -C "$repo" rev-list --reverse "$base..$tip"); do
  m=$(git -C "$repo" log -1 --format=%B "$c"); s=$(echo "$c" | cut -c1-9)
  echo "$m" | grep -qi '^co-authored-by' && echo "  $s: Co-Authored-By trailer"
  echo "$m" | awk -v c="$s" 'length > 80 {print "  " c ": line over 80: " substr($0,1,40) "..."}'
  echo "$m" | grep -qiE 'claude-scratchpad|\.tsv|\breview(er|ed)?\b|round [0-9]' \
    && echo "  $s: message names scratch files or the review"
done
exit 0
