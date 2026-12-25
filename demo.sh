#!/bin/sh
# Shows one failure (raft issue 696), replays it, and runs the same seed with
# the fix proposed for it. Exits with an error if any step goes another way.
# Needs git, and Go 1.26 or later. The first run downloads and compiles raft.
set -eu
cd "$(dirname "$0")"
seed=45
failure='no commit after faults: leadership transfer in progress'
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

stop() { echo "demo: $1" >&2; exit 1; }
# field NAME FILE prints one value from the result, the last line of a run.
field() { tail -n 1 "$2" | sed -n "s/.*\"$1\":\"\{0,1\}\([^\",}]*\).*/\1/p"; }
replay() { ./bin/raftsim replay -set 696 -seed $seed "$@"; }

echo "Building. The first time takes a minute or two."
go build -o bin/raftsim ./cmd/raftsim

echo
echo "1. Seed $seed, on raft before the fix"
replay >"$tmp/first"
awk '/^[0-9]+ faults end$/ { printf "   %.1f s of virtual time: all faults end\n", $1 / 1e9 }' "$tmp/first"
awk -v ms="$(field at_ms "$tmp/first")" -v text="$(field text "$tmp/first")" \
    'BEGIN { printf "   %.1f s: FAILURE, %s\n", ms / 1e3, text }'
echo "   steps $(field steps "$tmp/first"), hash $(field hash "$tmp/first")"
[ "$(field text "$tmp/first")" = "$failure" ] || stop "seed $seed did not fail as expected"

echo
echo "2. The same seed again, in a new process"
replay >"$tmp/second"
echo "   steps $(field steps "$tmp/second"), hash $(field hash "$tmp/second")"
[ "$(field text "$tmp/second")" = "$failure" ] || stop "the replay did not fail in the same way"
[ "$(field hash "$tmp/first")" = "$(field hash "$tmp/second")" ] || stop "the replay took another path"
echo "   same failure, same hash"

echo
echo "3. The same seed with the proposed fix (hashicorp/raft pull request 708)"
# The fix is not in raft's main branch, so fetch it by its id if the pull request has moved on.
fix=$(sed -n '/"id": "696"/,/}/s/.*"after": "\([0-9a-f]*\)".*/\1/p' bugs.json)
git -C .work/raft.git cat-file -e "$fix" 2>/dev/null || git -C .work/raft.git fetch -q origin "$fix"
replay -side after >"$tmp/after"
echo "   steps $(field steps "$tmp/after"), hash $(field hash "$tmp/after")"
if grep -q VIOLATION "$tmp/after"; then stop "seed $seed still fails with the fix"; fi
[ -n "$(field hash "$tmp/after")" ] || stop "the run with the fix did not finish"
echo "   no failure"
