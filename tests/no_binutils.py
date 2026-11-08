#!/usr/bin/env python3
"""Wrap a compiler so it runs with as, ld and objcopy on its PATH replaced by guards that fail and leave a marker."""
import argparse
from pathlib import Path

TOOLS = ('as', 'ld', 'objcopy')


def wrap(compiler, directory):
    """Write DIRECTORY/scarpc and its guards; return (wrapper, marker). The marker appears if a guard ran."""
    directory = Path(directory).resolve()
    guards, marker = directory/'guards', directory/'binutils-called'
    guards.mkdir(parents=True, exist_ok=True)
    marker.unlink(missing_ok=True)
    for tool in TOOLS:
        (guards/tool).write_text(f'#!/bin/sh\nprintf "%s\\n" "{tool} $*" >> "{marker}"\nexit 99\n')
        (guards/tool).chmod(0o755)
    wrapper = directory/'scarpc'
    # Only the compiler's own PATH is restricted; tests still run as, cc and readelf themselves.
    # The tests also check the debug information of every compile (SCARPC_VERIFY_DEBUG).
    wrapper.write_text(f'#!/bin/sh\nPATH="{guards}:$PATH"\nSCARPC_VERIFY_DEBUG=1\nexport PATH SCARPC_VERIFY_DEBUG\nexec "{Path(compiler).resolve()}" "$@"\n')
    wrapper.chmod(0o755)
    return wrapper, marker


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    args = parser.parse_args()
    print(wrap(args.compiler, args.out)[0])


if __name__ == '__main__':
    main()
