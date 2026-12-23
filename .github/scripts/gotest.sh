#!/usr/bin/env bash
# Runs `go test -json` with the given arguments and keeps the log readable:
# it prints each package's result line, the output of every test that did not
# pass or skip (a failure, a race report, or the test a timeout caught
# running), and then the slowest packages and top-level tests. It exits with
# go test's status, or with 1 when a top-level test named in GOTEST_MUST_PASS
# (space separated) did not pass: a skipped test's output is dropped, so its
# skip would otherwise go unseen.
#
# GOTEST_SHARD="<package>=<n>" splits that package's tests over n test
# processes that run beside the other packages' (one package is one process,
# and one of the CI job's packages takes longer than all the others together).
# The flags then come first and the package patterns after a "--", so the
# script can take the sharded package out of them:
#   GOTEST_SHARD=./internal/botclient=4 gotest.sh -race -timeout 20m -- ./...
# GOTEST_SHARD_PROCS sets GOMAXPROCS of the shards' processes, so that shards
# and the other packages' processes, which a -p flag bounds, fit the cores.
# Every process gets the same flags. The tests of the sharded package are
# listed by `go test -list` when the script runs and dealt out one by one, so
# a test added later is in a shard without a change here, and the script
# fails when a listed test did not start exactly once. The events of every
# process are joined, so the summary, the counts and GOTEST_MUST_PASS see them
# all, and the exit status is the first failing process's.
#
# GOTEST_RUNNER="<i>/<n>" (with GOTEST_SHARD) splits the run over n machines,
# each running this script with its own i from 0: machine 0 runs the other
# packages, and the shards are dealt out over the rest. Every machine works
# out the same deal from the same list, so each test runs on exactly one as
# long as every i of n runs. A test named in GOTEST_MUST_PASS is then one of
# the sharded package's: it has to be in the list on every machine that has
# the list, and to pass on the one it was dealt to.
set -uo pipefail

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT
events="$workdir/events"

flags=() patterns=() split=0
for arg in "$@"; do
  if [ "$split" = 0 ] && [ "$arg" = -- ]; then
    split=1
  elif [ "$split" = 1 ]; then
    patterns+=("$arg")
  else
    flags+=("$arg")
  fi
done

if [ -n "${GOTEST_RUNNER:-}" ] && [ -z "${GOTEST_SHARD:-}" ]; then
  echo "gotest.sh: GOTEST_RUNNER needs GOTEST_SHARD" >&2
  exit 2
fi

if [ -z "${GOTEST_SHARD:-}" ]; then
  go test -json "$@" >"$events"
  status=$?
else
  shard_pkg="${GOTEST_SHARD%=*}"
  shards="${GOTEST_SHARD##*=}"
  if [ "$split" = 0 ] || [ "${#patterns[@]}" = 0 ] || [ "$shard_pkg" = "$GOTEST_SHARD" ] ||
    ! [[ "$shards" =~ ^[1-9][0-9]*$ ]]; then
    echo "gotest.sh: GOTEST_SHARD=<package>=<n> needs the flags, then --, then the package patterns" >&2
    exit 2
  fi
  runner=0 runners=1
  if [ -n "${GOTEST_RUNNER:-}" ]; then
    runner="${GOTEST_RUNNER%/*}" runners="${GOTEST_RUNNER##*/}"
    if ! [[ "$GOTEST_RUNNER" =~ ^(0|[1-9][0-9]*)/[1-9][0-9]*$ ]] || ((runners < 2 || runner >= runners || shards < runners - 1)); then
      echo "gotest.sh: GOTEST_RUNNER=<i>/<n> needs 0 <= i < n, n of 2 or more, and a shard for each machine after the first" >&2
      exit 2
    fi
  fi
  shard_pkg="$(go list "$shard_pkg")" || exit 2
  all="$(go list "${patterns[@]}")" || exit 2
  mapfile -t rest < <(grep -vxF "$shard_pkg" <<<"$all")

  pids=() gomax=()
  if [ -n "${GOTEST_SHARD_PROCS:-}" ]; then gomax=(env "GOMAXPROCS=$GOTEST_SHARD_PROCS"); fi
  if [ "$runner" = 0 ] && [ "${#rest[@]}" -gt 0 ]; then
    go test -json "${flags[@]}" "${rest[@]}" >"$workdir/rest.json" &
    pids+=($!)
  fi

  : >"$workdir/mine.txt"
  if [ "$runner" != 0 ] || [ "$runners" = 1 ]; then
    # Test, Fuzz and Example lines only: `-list` also prints benchmarks and its
    # own "ok" line, and TestMain is not listed.
    go test "${flags[@]}" -list '.*' "$shard_pkg" >"$workdir/list.txt" || {
      cat "$workdir/list.txt"
      echo "gotest.sh: go test -list failed for $shard_pkg"
      kill "${pids[@]}" 2>/dev/null
      exit 1
    }
    grep -E '^(Test|Fuzz|Example)' "$workdir/list.txt" >"$workdir/tests.txt"
    echo "$shard_pkg: $(wc -l <"$workdir/tests.txt") tests over $shards processes"
    for ((k = 0; k < shards; k++)); do
      if ((runners > 1 && k % (runners - 1) != runner - 1)); then continue; fi
      # Dealt out by line, so the tests of one file land in different shards:
      # one slow file does not make one slow shard.
      awk -v n="$shards" -v k="$k" 'NR % n == k' "$workdir/tests.txt" >"$workdir/shard$k.txt"
      [ -s "$workdir/shard$k.txt" ] || continue
      cat "$workdir/shard$k.txt" >>"$workdir/mine.txt"
      "${gomax[@]}" go test -json "${flags[@]}" -run "^($(paste -sd '|' "$workdir/shard$k.txt"))\$" "$shard_pkg" >"$workdir/shard$k.json" &
      pids+=($!)
    done
    if [ "$runners" -gt 1 ]; then echo "This machine ($GOTEST_RUNNER) runs $(wc -l <"$workdir/mine.txt") of them"; fi
  fi

  status=0
  for pid in "${pids[@]}"; do
    wait "$pid"
    rc=$?
    if [ "$rc" != 0 ] && [ "$status" = 0 ]; then status=$rc; fi
  done
  cat "$workdir"/*.json >"$events"

  # Every test dealt to this machine started in exactly one process.
  problem="$(jq -nr --raw-input --slurpfile listed <(jq -R . "$workdir/mine.txt") --arg pkg "$shard_pkg" '
    [inputs | fromjson? | select(.Action == "run" and .Package == $pkg and .Test != null and (.Test | contains("/") | not)) | .Test]
    | group_by(.) as $runs
    | ($listed - ($runs | map(.[0]))) as $missing
    | ($runs | map(select(length > 1) | .[0])) as $twice
    | (if ($missing | length) > 0 then "\($missing | length) listed tests did not start: \($missing[:5] | join(" "))" else empty end),
      (if ($twice | length) > 0 then "\($twice | length) tests started twice: \($twice[:5] | join(" "))" else empty end)
  ' "$events")" || problem="the check of the shards' tests failed"
  if [ -n "$problem" ]; then
    echo "$problem"
    echo "gotest.sh: the shards of $shard_pkg did not run its tests exactly once"
    status=1
  fi
fi

# A line that is not a test event (a build error printed before the stream
# started) is printed as it is. A passed or skipped test's output is dropped
# only up to its own --- PASS or --- SKIP line: go test hands runtime output
# that belongs to no test (a timeout panic and its goroutine dump, a panic in
# a reader or brain goroutine) to whichever test printed last, which in a
# parallel suite has usually already passed.
jq -nrj --raw-input '
  [inputs | fromjson? // {Action: "output", Output: (. + "\n")}] as $events
  | (reduce range(0; $events | length) as $i ({};
      $events[$i] as $e
      | if $e.Test != null and $e.Action == "output"
           and ($e.Output | test("^\\s*--- (PASS|SKIP): "))
        then .["\($e.Package) \($e.Test)"] = $i else . end)) as $settled
  | range(0; $events | length) as $i
  | $events[$i]
  | select(.Action == "output" or .Action == "build-output")
  | select(.Test == null or ($settled["\(.Package) \(.Test)"] // -1) < $i)
  | .Output
' "$events"

# The counts of skipped and run tests, so a run where tests stopped running
# shows up as a jump.
echo
echo "Skipped tests: $(jq -n --raw-input '[inputs | fromjson? | select(.Action == "skip" and .Test != null)] | length' "$events")"
# Subtests count as tests here, like the skipped ones above; the second count
# is the top-level tests alone.
jq -nr --raw-input '
  [inputs | fromjson? | select((.Action == "pass" or .Action == "fail") and .Test != null)] as $ran
  | "Tests run: \($ran | length) (\([$ran[] | select(.Test | contains("/") | not)] | length) top-level)"
' "$events"

# Subtests are left out, so a parent's time is not counted twice.
echo
echo "Slowest packages and tests:"
jq -nr --raw-input --argjson n 40 '
  [inputs | fromjson? | select(.Action == "pass" and (.Elapsed // 0) > 0)] as $passed
  | ([$passed[] | select(.Test == null)]
      | sort_by(-.Elapsed) | .[:$n][] | "package \(.Package) \(.Elapsed)s"),
    ([$passed[] | select(.Test != null and (.Test | contains("/") | not))]
      | sort_by(-.Elapsed) | .[:$n][] | "test \(.Package) \(.Test) \(.Elapsed)s")
' "$events" || true

# A test the caller counts on: a skip, a rename or a run that never reached it
# fails here.
for name in ${GOTEST_MUST_PASS:-}; do
  if [ -n "${GOTEST_RUNNER:-}" ] && ! grep -qxF "$name" "$workdir/mine.txt"; then
    if [ "$runner" = 0 ] || grep -qxF "$name" "$workdir/tests.txt"; then
      printf '\nRequired test runs on another machine: %s\n' "$name"
      continue
    fi
  fi
  if jq -en --raw-input --arg name "$name" \
    'any(inputs | fromjson?; .Test == $name and .Action == "pass")' "$events" >/dev/null; then
    printf '\nRequired test passed: %s\n' "$name"
  else
    printf '\nRequired test did not pass: %s\n' "$name"
    status=1
  fi
done

exit "$status"
