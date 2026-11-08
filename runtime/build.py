#!/usr/bin/env python3
"""Build the SCARP program runtime module into a relocatable object (no C compiler)."""
import argparse
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def run(*args):
    subprocess.run(list(map(str, args)), check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=ROOT / 'out/scarpc')
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--jobs', default='16')
    args = parser.parse_args()
    out = args.out.resolve()
    out.parent.mkdir(parents=True, exist_ok=True)
    # Each invocation owns its complete link input, including concurrent builds.
    # Publish only after compilation and packaging succeed.
    with tempfile.TemporaryDirectory(prefix=f'.{out.name}-', dir=out.parent) as td:
        work = Path(td)
        obj = work / 'scarp_rt.o'
        run(args.compiler, ROOT / 'runtime/scarp_rt.scarp', '-o', obj, '--jobs', args.jobs)
        packed = work / 'runtime.o'
        # ld -r only packages relocatable SCARP objects; libc stays unresolved.
        run('ld', '-r', '-o', packed, obj)
        packed.replace(out)


if __name__ == '__main__':
    main()
