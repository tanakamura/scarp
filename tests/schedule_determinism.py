#!/usr/bin/env python3
"""The output does not depend on the scheduler nor on the cache (docs/implementation_note/scarpc_v1_fastcompile_design.md,
"決定性"): with --jobs 1, --jobs 8 and three --schedule-seed orders, every program gives the same object,
the same assembly text and the same diagnostics as with --no-cache. The schedules share one cache, so
the first builds it and the others take from it. Only scarpc v1 has the scheduler (make scarpc-test)."""
import argparse
from pathlib import Path
import subprocess
import tempfile

from support import ROOT

PROGRAMS = ['scarpc/main.scarp', 'examples/clox/scarp/main.scarp', 'examples/aobench/main.scarp',
            'examples/json/scarp/main.scarp', 'examples/defer.scarp', 'tests/data/inline_generic_threads.scarp']
SCHEDULES = [['--jobs', '1'], ['--jobs', '8'], ['--jobs', '8', '--schedule-seed', '1'],
             ['--jobs', '8', '--schedule-seed', '2'], ['--jobs', '3', '--schedule-seed', '3']]


def outputs(compiler, entry, schedule, work):
    obj, asm = work/'p.o', work/'p.s'
    obj.unlink(missing_ok=True)
    asm.unlink(missing_ok=True)
    a = subprocess.run([compiler, entry, '-o', obj, *schedule], cwd=ROOT, capture_output=True, timeout=300)
    b = subprocess.run([compiler, entry, '-S', '-o', asm, *schedule], cwd=ROOT, capture_output=True, timeout=300)
    return (a.returncode, a.stderr, obj.read_bytes() if obj.exists() else b'',
            b.returncode, asm.read_bytes() if asm.exists() else b'')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    # Programs that compile, and every rejected example: their diagnostics come from several Bodies.
    entries = [ROOT/p for p in PROGRAMS if (ROOT/p).exists()]
    entries += sorted((ROOT/'examples/specs').glob('*/ng-*.scarp'))
    checked = 0
    with tempfile.TemporaryDirectory(dir=ROOT/'out') as tmp:
        work = Path(tmp)
        cache = ['--cache-dir', str(work/'cache')]
        for entry in entries:
            first = outputs(args.compiler, entry, ['--no-cache'], work)
            for schedule in SCHEDULES:
                got = outputs(args.compiler, entry, [*schedule, *cache], work)
                if got != first:
                    raise SystemExit(f'{entry.relative_to(ROOT)}: {" ".join(schedule)} with the cache differs from --no-cache')
            checked += 1
    print(f'schedule determinism: {checked} programs give the same object, assembly and diagnostics under {len(SCHEDULES)} schedules, with the cache and without')


if __name__ == '__main__':
    main()
