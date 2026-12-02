#!/bin/sh
# Usage: scripts/eval-gate.sh <provider> <model>  - gate the newest result file for that model.
set -eu
prefix="$1_$(printf %s "$2" | tr :/ __)__"
file=$(ls -t eval/results/"$prefix"*.json 2>/dev/null | head -1 || true)
[ -n "$file" ] || { echo "no result for $1:$2 in eval/results - run make eval first" >&2; exit 1; }
exec go run ./cmd/bench gate -file "$file"
