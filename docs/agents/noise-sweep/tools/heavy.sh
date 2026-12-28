#!/bin/bash
# heavy.sh <cmd...> - the machine-wide slots for anything that loads a
# datastore or catalog, builds or tests Go, or parses a large file.
# Waits for the slot, a live guard.sh and free memory; stops its own command
# (exit 99) when that outgrows HEAVY_MAX_GB or the machine runs low.
# While .heavy/SLOT2 exists there is a second, smaller slot: 6 GB, entered at
# 50% free memory, given up at 32%. HEAVY_MAIN=1 asks for the main slot only.
S=${MTGBAN_SCRATCH:-$HOME/src/claude-scratchpad}/ci-sweep/.heavy
mkdir -p "$S"
free() { sysctl -n kern.memorystatus_level; }
if [ "$1" != --inner ]; then
  [ $# -gt 0 ] || { echo "usage: heavy.sh <cmd...>" >&2; exit 64; }
  export HEAVY_SLOT=1
  while [ -e "$S/SLOT2" ] && [ -z "$HEAVY_MAIN" ]; do
    /usr/bin/lockf -s -k -t 0 "$S/slot.lock" true && break
    if [ "$(free)" -ge 50 ] && /usr/bin/lockf -s -k -t 0 "$S/slot2.lock" true; then
      HEAVY_SLOT=2 exec /usr/bin/lockf -k "$S/slot2.lock" "$0" --inner "$@"
    fi
    sleep 2
  done
  exec /usr/bin/lockf -k "$S/slot.lock" "$0" --inner "$@"
fi
shift
enter=40 leave=25 cap=${HEAVY_MAX_GB:-9} hint="make it smaller, do not just retry"
if [ "$HEAVY_SLOT" = 2 ]; then
  enter=50 leave=32 cap=6 hint="second slot too small for it: run it again with HEAVY_MAIN=1 set"
fi
while true; do
  beat=$(stat -f %m "$S/guard.beat" 2>/dev/null || echo 0)
  [ ! -e "$S/PAUSE" ] && [ $(($(date +%s) - beat)) -lt 30 ] && [ "$(free)" -ge $enter ] && break
  sleep 2
done
export GOMEMLIMIT=${GOMEMLIMIT:-7GiB} GOMAXPROCS=${GOMAXPROCS:-6}
case " $GOFLAGS " in *" -p="*) ;; *) export GOFLAGS="$GOFLAGS -p=2" ;; esac
max=$(awk -v g="$cap" 'BEGIN{printf "%d", g*1048576}')
set -m
nice -n 10 "$@" <&0 &
child=$!
set +m
trap 'kill -TERM -- -$child 2>/dev/null; exit 143' TERM INT HUP
while kill -0 "$child" 2>/dev/null; do
  rss=$(ps -axo pgid=,rss= | awk -v g="$child" '$1==g{s+=$2} END{print s+0}')
  f=$(free)
  if [ "$rss" -gt "$max" ] || [ "$f" -lt $leave ]; then
    echo "heavy.sh: stopped, using $((rss / 1024)) MB with ${f}% memory free: $hint" >&2
    kill -TERM -- "-$child" 2>/dev/null; sleep 2; kill -KILL -- "-$child" 2>/dev/null
    wait "$child" 2>/dev/null
    exit 99
  fi
  sleep 0.5
done
wait "$child"
