#!/bin/bash
# guard.sh <sweep-dir> - run in the background for the whole sweep. Every 3 s
# it refreshes the heartbeat heavy.sh needs. When free memory falls under 25%
# or swap passes 8 GB it writes PAUSE (no heavy command starts), stops this
# session's largest command processes until memory recovers, and exits, so
# the main loop is woken. Remove PAUSE and start it again to go on.
D=${1:?usage: guard.sh <sweep-dir>}
S=${MTGBAN_SCRATCH:-$HOME/src/claude-scratchpad}/ci-sweep/.heavy
R=${GO_MTGBAN:-$HOME/src/go-mtgban}
mkdir -p "$S"
root=$$
while [ "$root" -gt 1 ]; do
  case "$(ps -o comm= -p "$root")" in *claude*) break ;; esac
  root=$(ps -o ppid= -p "$root" | tr -d ' ')
done
[ "${root:-1}" -gt 1 ] || { echo "guard: no claude ancestor"; exit 2; }
# pid, MB and name of this session's data processes: under a shell of $root,
# or running something out of the sweep directory.
mine() {
  ps -axo pid=,ppid=,rss=,command= | awk -v root="$root" -v dir="$D" '
    { pid=$1; pp[pid]=$2; rss[pid]=$3; n=$4; sub(/.*\//,"",n); name[pid]=n; $1=$2=$3=""; cmd[pid]=$0 }
    END { for (p in name) {
      if (name[p] !~ /(\.test|\.bin)$|^([Pp]ython[0-9.]*|go|compile|link|vet|jq|node)$/ && index(cmd[p], dir "/")==0) continue
      if (name[p] ~ /^(zsh|bash|sh|lockf|guard.sh|heavy.sh)$/) continue
      ok=index(cmd[p], dir "/")>0; sh=0; q=p
      for (i=0; i<40 && q>1; i++) { q=pp[q]; if (name[q] ~ /^-?(zsh|bash|sh)$/) sh=1; if (q==root) { if (sh) ok=1; break } }
      if (ok) print p, int(rss[p]/1024), name[p]
    } }' | sort -k2 -nr
}
[ "$2" = --list ] && { echo "root $root"; mine; exit 0; }
[ -e "$S/PAUSE" ] && { echo "guard: PAUSE is set, remove it first"; exit 2; }
n=0
while true; do
  touch "$S/guard.beat"
  f=$(sysctl -n kern.memorystatus_level)
  sw=$(sysctl -n vm.swapusage | sed -E 's/.*used = ([0-9]+).*/\1/')
  if [ $((n % 10)) = 0 ]; then
    echo "$(date +%H:%M:%S) free=$f swap=${sw}M mine=$(mine | awk '{s+=$2} END{print s+0}')M load=$(sysctl -n vm.loadavg)" >> "$D/mem.log"
  fi
  if [ "$f" -lt 25 ] || [ "$sw" -gt 8192 ]; then
    touch "$S/PAUSE"
    echo "GUARD TRIPPED free=${f}% swap=${sw}M; stopping this session's largest processes"
    for i in 1 2 3 4 5 6 7 8; do
      [ "$(sysctl -n kern.memorystatus_level)" -ge 35 ] && break
      set -- $(mine | head -1); [ -n "$1" ] || break
      echo "stopped $3 pid $1 (${2} MB)"; kill -TERM "$1"; sleep 2; kill -KILL "$1" 2>/dev/null
    done
    echo "free now $(sysctl -n kern.memorystatus_level)%"; exit 3
  fi
  if [ $((n % 20)) = 0 ] && ! git -C "$R" rev-parse -q --verify refs/remotes/origin/master >/dev/null; then
    git -C "$R" -c credential.helper= -c 'credential.helper=!gh auth git-credential' fetch -q https://github.com/mtgban/go-mtgban.git +refs/heads/master:refs/remotes/origin/master
  fi
  n=$((n + 1)); sleep 3
done
