#!/bin/sh
# Named-source execution fixtures; common to every native implementation.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
SCARP=${SCARP:-$ROOT/out/scarpc}
CC=${CC:-cc}
JOBS=${SCARP_JOBS:-1}
WORK=$(mktemp -d "$ROOT/out/run-tests-XXXXXX")
trap 'rm -rf "$WORK"' EXIT HUP INT TERM
python3 "$ROOT/runtime/build.py" --compiler "$SCARP" --out "$WORK/runtime.o"
pass=0
for source in "$ROOT"/tests/run/*.scarp; do
    name=$(basename "$source" .scarp)
    dir="$WORK/$name"
    mkdir -p "$dir"
    "$SCARP" "$source" -o "$dir/module.o" --jobs "$JOBS" --no-cache
    if [ -f "$ROOT/tests/run/$name.c" ]; then
        "$CC" -std=c11 -O1 -c "$ROOT/tests/run/$name.c" -o "$dir/companion.o"
        "$CC" -no-pie "$dir/module.o" "$dir/companion.o" "$WORK/runtime.o" -o "$dir/program"
    else
        "$CC" -no-pie "$dir/module.o" "$WORK/runtime.o" -o "$dir/program"
    fi
    status=0
    "$dir/program" > "$dir/stdout" 2>&1 || status=$?
    expected=0
    if [ -f "$ROOT/tests/run/$name.exit" ]; then expected=$(cat "$ROOT/tests/run/$name.exit"); fi
    if [ "$status" != "$expected" ]; then echo "FAIL $name: exit $status, expected $expected"; exit 1; fi
    diff -u "$ROOT/tests/run/$name.out" "$dir/stdout"
    pass=$((pass + 1))
done
printf 'named-source execution: %s fixtures passed (jobs=%s)\n' "$pass" "$JOBS"
