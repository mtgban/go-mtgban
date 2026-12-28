#!/bin/bash
# GB of memory footprint (top's MEM, compressed pages included; RSS falls as
# pressure rises) held by the claude process tree plus every Go build/test
# process (*.test, go, compile, link, vet), whatever its parent.
{ ps -axo pid=,ppid=,command= | sed 's/^/P /'; top -l 1 -stats pid,mem -n 100000 | awk 'NR>1 && $1 ~ /^[0-9]+$/ {print "T", $1, $2}'; } | awk '
function gb(s,  v,u) { v=s+0; u=s; gsub(/[0-9.+-]/,"",u)
  if (u=="K") return v/1048576; if (u=="M") return v/1024; if (u=="G") return v; if (u=="B") return v/1073741824; return 0 }
$1=="P" { pid=$2; ppid[pid]=$3; c=""; for (i=4;i<=NF;i++) c=c" "$i; cmd[pid]=tolower(c); n=$4; sub(/.*\//,"",n); base[pid]=n; next }
$1=="T" { mem[$2]=gb($3) }
END {
  for (p in cmd) if (cmd[p] ~ /claude/) root[p]=1
  total=0
  for (p in mem) {
    b=base[p]; hit=(b ~ /\.test$/ || b=="go" || b=="compile" || b=="link" || b=="vet")
    q=p; guard=0
    while (!hit && q != "" && q != 0 && q != 1 && guard < 64) { if (q in root) { hit=1; break } q=ppid[q]; guard++ }
    if (hit) total+=mem[p]
  }
  printf "%.1f\n", total
}'
