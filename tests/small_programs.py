#!/usr/bin/env python3
"""Acceptance of bench/feature-development/small-001: fib prints F(0)..F(90), qsort prints 1000
pseudo-random numbers in ascending order; each one per line, exit status 0, nothing on stderr."""
import argparse
from pathlib import Path
import subprocess


def fibonacci():
    a, b = 0, 1
    for _ in range(91):
        yield a
        a, b = b, a + b


def numbers():
    x = 42
    for _ in range(1000):
        x = (x * 1103515245 + 12345) % 2**31
        yield x % 1000000


EXPECTED = {
    'fib': ''.join(f'{n}\n' for n in fibonacci()),
    'qsort': ''.join(f'{n}\n' for n in sorted(numbers())),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('fib', type=Path)
    parser.add_argument('qsort', type=Path)
    args = parser.parse_args()
    failed = []
    for name, program in (('fib', args.fib), ('qsort', args.qsort)):
        r = subprocess.run([program.resolve()], capture_output=True, text=True, timeout=60)
        if (r.returncode, r.stdout, r.stderr) != (0, EXPECTED[name], ''):
            got = r.stdout.splitlines()
            want = EXPECTED[name].splitlines()
            first = next((i for i, (g, w) in enumerate(zip(got, want)) if g != w), min(len(got), len(want)))
            failed.append(f'{name}: exit {r.returncode}, {len(got)} lines (expected {len(want)}), '
                          f'first difference at line {first + 1}: got {got[first] if first < len(got) else "nothing"!r}, '
                          f'expected {want[first] if first < len(want) else "nothing"!r}; stderr {r.stderr[:200]!r}')
    if failed:
        raise SystemExit('\n'.join(failed))
    print('small programs: fib and qsort print what they should')


if __name__ == '__main__':
    main()
