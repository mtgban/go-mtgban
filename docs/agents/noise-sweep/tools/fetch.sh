#!/bin/bash
# fetch.sh <dir> - pull the latest completed CI run per bantool workflow
# into <dir>/logs/. Targets come from the repo's own workflow list, so none
# is missed or stale.
D=${1:?usage: fetch.sh <dir>}
mkdir -p "$D/runs" "$D/logs" "$D/incidents"

# gh's default --limit is 50, and the limit counts disabled workflows before
# dropping them, so it has to pass the number of workflows in the repo.
# Each workflow's own name is "<game> / <store>", so there is no game list
# to keep in sync as games are added.
gh workflow list --repo mtgban/go-mtgban --limit 1000 --json name,path \
  --jq '.[] | select(.path|test("/bantool-"))
             | select(.path|test("syplist|ninetyfive|tcgdirectnet")|not)
             | .name | split(" / ") | "\(.[0]) \(.[1])"' \
  > "$D/game-target.txt"

: > "$D/runs/index.tsv"
while read -r game target; do
  line=$(gh run list --repo mtgban/go-mtgban --workflow "bantool-$game-$target.yml" --limit 5 \
    --json databaseId,conclusion,status,createdAt,headSha \
    --jq "[.[] | select(.status==\"completed\")][0] | \"$game\t$target\t\(.databaseId)\t\(.conclusion)\t\(.createdAt)\t\(.headSha[0:9])\"" 2>>"$D/runs/_errors.txt")
  [ -z "$line" -o "$line" = "null" ] && line="$game	$target	NONE	no-runs		"
  echo "$line" >> "$D/runs/index.tsv"
done < "$D/game-target.txt"

fetch() {
  game=$1; target=$2; id=$3; dir=$4
  [ "$id" = "NONE" ] && return
  gh run view "$id" --repo mtgban/go-mtgban --log > "$dir/logs/$game--$target.log" 2>>"$dir/logs/_gh-errors.txt" \
    || echo "FAILED $game $target $id" >> "$dir/logs/_errors.txt"
}
export -f fetch
: > "$D/logs/_errors.txt"
awk -F'\t' '{print $1, $2, $3}' "$D/runs/index.tsv" | xargs -P 4 -L 1 bash -c 'fetch $0 $1 $2 "'"$D"'"'
echo "done: $(ls "$D"/logs/*.log 2>/dev/null | wc -l | tr -d ' ') logs, $(wc -l < "$D/logs/_errors.txt" | tr -d ' ') errors"
