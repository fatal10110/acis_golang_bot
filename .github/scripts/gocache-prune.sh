#!/usr/bin/env bash
# Keeps a cache that main saves on every push from carrying every earlier
# build forward and growing without bound: it drops the entries of Go build
# caches that the job did not use.
#
#   gocache-prune.sh mark <dir>...   after the restore, before the first use
#   gocache-prune.sh drop <dir>...   after the last use, before the save
#
# golangci-lint's cache is a copy of Go's, with the same files and rules. Go
# refreshes an entry's mtime when it uses one older than an hour, so
# backdating them all first marks every entry the job reads. Two hours stays
# well inside Go's own 5-day trim.
set -euo pipefail

mode="${1:-}"
if [ $# -lt 2 ] || { [ "$mode" != mark ] && [ "$mode" != drop ]; }; then
  echo "usage: gocache-prune.sh mark|drop <dir>..." >&2
  exit 2
fi
shift
start="${RUNNER_TEMP:?}/gocache-start"

if [ "$mode" = mark ]; then
  mkdir -p "$@"
  find "$@" -type f -name '*-[ad]' -exec touch -d '2 hours ago' {} +
  touch "$start"
  exit
fi

for dir in "$@"; do
  # Go skips writing an output it already holds byte for byte, so an action
  # entry written this run can name an output file left backdated; keep the
  # output of every kept entry before dropping the rest.
  (
    cd "$dir"
    find . -type f -name '*-a' -newer "$start" \
      -exec awk '{print substr($3, 1, 2) "/" $3 "-d"}' {} + | xargs -r touch -c
    find . -type f -name '*-[ad]' ! -newer "$start" -delete
  )
done
du -sh "$@"
