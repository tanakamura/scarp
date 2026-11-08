#!/usr/bin/env python3
"""The allocation layer (docs/implementation_note/scarpc_v1_fastcompile_design.md, "memory"): every byte a run
takes is given back by its owner when the run ends. Each command runs with --check-leaks (which fails the run
when something is still held) and --poison-free (which fills what is given back, so that a use after it breaks),
and must end as it does without them: the spec examples checked and built, scarpc itself built on 1 and 8 threads,
with and without the cache, -S, --verify-debug, and the tools (refs, stmt, debug, fmt). Only scarpc v1 has the
layer (make scarpc-test)."""
import argparse
from pathlib import Path
import subprocess
import tempfile

from support import ROOT

FLAGS = ['--check-leaks', '--poison-free']


def run(compiler, *args):
    return subprocess.run([compiler, *map(str, args)], capture_output=True, timeout=300)


def same_end(compiler, *args):
    """Runs args with and without the flags; they must end alike, and the checked run must hold nothing."""
    plain = run(compiler, *args)
    checked = run(compiler, *args, *FLAGS)
    err = checked.stderr.decode(errors='replace')
    assert 'memory not given back' not in err, (args, err[-2000:])
    assert checked.returncode == plain.returncode, (args, plain.returncode, checked.returncode, err[-2000:])
    assert checked.stdout == plain.stdout, args
    return checked


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    compiler = args.compiler
    count = 0
    with tempfile.TemporaryDirectory(dir=ROOT/'out') as tmp:
        work = Path(tmp)
        for source in sorted((ROOT/'examples/specs').glob('*/*.scarp')):
            same_end(compiler, 'check', source)
            same_end(compiler, source, '-o', work/'example.o', '--no-cache')
            count += 2
        entry = ROOT/'scarpc/main.scarp'
        cache = ['--cache-dir', work/'cache']
        for build in (['--no-cache', '--jobs', '1'], ['--no-cache', '--jobs', '8'], cache, cache,
                      [*cache, '--verify-cache'], ['--no-cache', '--verify-debug']):
            done = same_end(compiler, entry, '-o', work/'scarpc.o', *build)
            assert done.returncode == 0, (build, done.stderr.decode(errors='replace')[-2000:])
            count += 1
        done = same_end(compiler, '-S', entry, '-o', work/'scarpc.s', '--no-cache')
        assert done.returncode == 0, done.stderr.decode(errors='replace')[-2000:]
        linked = subprocess.run(['cc', '-no-pie', work/'scarpc.o', '-lm', '-o', work/'scarpc'], capture_output=True)
        assert linked.returncode == 0, linked.stderr.decode()
        for tool in (['refs', entry, 'vtype_new'], ['stmt', entry, 'scarpc/check/types.scarp:100'],
                     ['fmt', ROOT/'scarpc/check/ast.scarp'],
                     ['debug', entry, 'locate', '--binary', work/'scarpc', '--function', 'vtype_new', '--offset', '8']):
            done = same_end(compiler, *tool)
            assert done.returncode == 0, (tool, done.stderr.decode(errors='replace')[-2000:])
            count += 1
    print(f'check leaks: {count} runs give back every byte they take, and end as they do without the check')


if __name__ == '__main__':
    main()
