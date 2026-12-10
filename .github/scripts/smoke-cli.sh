#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo 'usage: smoke-cli.sh <papercuts-binary>' >&2
  exit 2
fi
binary_directory=$(cd "$(dirname "$1")" && pwd)
binary="$binary_directory/$(basename "$1")"
if [[ ! -x $binary ]]; then
  printf 'papercuts binary is not executable: %s\n' "$binary" >&2
  exit 1
fi
repository=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)

root=$(mktemp -d)
trap 'rm -r -- "$root"' EXIT

# The first command of a new user: no setup, any directory, default store.
home="$root/home"
work="$root/any/directory"
mkdir -p "$home" "$work"
cd "$work"
env -u PAPERCUTS_DIR HOME="$home" "$binary" 'smoke: the first command ran without setup. Check: the default store.'
grep -F 'the first command ran without setup' "$home/.papercuts/captures.jsonl"
if [[ -n $(ls -A "$work") ]]; then
  echo 'capture wrote into the working directory' >&2
  exit 1
fi

export PAPERCUTS_DIR="$root/store"

# Commands written for v0.1.0 still record the friction.
"$binary" init --no-agents
"$binary" capture --global --severity low 'old form smoke'
printf 'stdin line one\nstdin line two\n' | "$binary" capture --severity medium --stdin
grep -F 'old form smoke' "$PAPERCUTS_DIR/captures.jsonl"
# The newline is stored as a JSON escape, so the pattern holds a literal backslash.
grep -F 'stdin line one\nstdin line two' "$PAPERCUTS_DIR/captures.jsonl"

# A mistyped command fails, says how to capture, and writes nothing.
if "$binary" status >"$root/status.out" 2>"$root/status.err"; then
  echo 'an unknown command unexpectedly succeeded' >&2
  exit 1
fi
grep -F 'to record friction run' "$root/status.err"
[[ $(wc -l <"$PAPERCUTS_DIR/captures.jsonl") -eq 2 ]]

# Triage puts a capture into the ranked queue.
id=$("$binary" list | awk 'NR == 1 { print $1 }')
"$binary" triage "$id" fix --priority 1 --note 'smoke note'
"$binary" queue >"$root/queue.out"
grep -F "$id" "$root/queue.out"
grep -F 'smoke note' "$root/queue.out"

# A v0.1.0 log imports once.
"$binary" import "$repository/testdata/legacy-v0.1.0-log.md" >"$root/import.out"
grep -E '^Imported [1-9]' "$root/import.out"
"$binary" import "$repository/testdata/legacy-v0.1.0-log.md" | grep -F 'Imported 0 captures'
