#!/usr/bin/env python3
"""Acceptance of a compiler: with as, ld and objcopy guarded and the debug information checked
(SCARPC_VERIFY_DEBUG), the candidate passes the named-source fixtures (jobs 1 and 16) and the
compiler test suites. Every step runs; the report lists each."""
import argparse
import os
from pathlib import Path
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT/'tests'))
from no_binutils import wrap  # noqa: E402

SUITES = ('integer_ops', 'float_conversion', 'object_layout', 'object_elf', 'porting_examples', 'spec_examples', 'json_scarp_smoke',
          'syntax_recovery', 'nesting', 'query', 'c2scarp')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True, help='the candidate compiler')
    parser.add_argument('--runner', type=Path, required=True, help='the candidate scarp-run')
    args = parser.parse_args()
    guarded, marker = wrap(args.compiler.resolve(), ROOT/'out/acceptance-guard'/args.compiler.resolve().parent.name)
    steps = [(f'fixtures jobs={jobs}', ['sh', 'tests/run_tests.sh'], {'SCARP': str(guarded), 'SCARP_JOBS': str(jobs)})
             for jobs in (1, 16)]
    steps += [(suite, [sys.executable, f'tests/{suite}.py', '--compiler', str(guarded)], {}) for suite in SUITES]
    steps.append(('debug_server', [sys.executable, 'tests/debug_server.py', '--compiler', str(guarded), '--runner', str(args.runner.resolve())], {}))
    failed = []
    for name, command, env in steps:
        start = time.monotonic()
        try:
            r = subprocess.run(command, cwd=ROOT, env={**os.environ, **env}, capture_output=True, text=True, timeout=3600)
            code, output = r.returncode, (r.stdout + r.stderr).strip()
        except subprocess.TimeoutExpired:
            code, output = 'timeout', ''
        status = 'passed' if code == 0 else f'FAILED ({code})'
        print(f'== {name}: {status} in {time.monotonic() - start:.1f}s')
        if code != 0:
            failed.append(name)
            lines = output.splitlines()
            print('\n'.join(lines[-40:]))
    if marker.exists():
        failed.append('binutils')
        print('== the candidate ran as, ld or objcopy:\n' + marker.read_text())
    if failed:
        raise SystemExit(f'acceptance: {len(failed)} of {len(steps)} steps failed: {", ".join(failed)}')
    print(f'acceptance: all {len(steps)} steps passed')


if __name__ == '__main__':
    main()
