#!/usr/bin/env python3
"""All integer widths, conversions, branch comparisons and C narrow returns."""
import argparse
from pathlib import Path
import tempfile
from support import ROOT, BOOTSTRAP, run


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='integer-ops-', dir=ROOT/'out') as td:
        work = Path(td); obj = work/'ops.o'
        run(compiler, ROOT/'tests/run/ops.scarp', '-o', obj, '--no-cache')
        for optimize in ('-O0', '-O2'):
            exe = work/'ops'
            run('cc', '-std=c11', optimize, '-no-pie', ROOT/'tests/run/ops.c', obj, '-o', exe)
            result = run(exe)
            assert result.stdout == (ROOT/'tests/run/ops.out').read_bytes(), result.stdout
    print('integer ops: 17,200 checks per C O0/O2 passed')


if __name__ == '__main__':
    main()
