#!/usr/bin/env python3
"""The speed of the generated code, beside clang's.

bench.py [--compiler out/scarpc] [--base OLD-SCARPC] [--cpu N] [--turns N] [--layouts N] [--only NAME,...]
         [--ssh HOST --ndk TOOLCHAIN]

Each kernel of compute, mixed and geometry is there in SCARP and in C. The C is compiled twice: low, -O2 without the vectors, the
unrolling, the tail calls and the memset and memcpy that clang makes of loops, which SCARP does not do either; and O2 as
it is. A table shows the milliseconds of the SCARP code, and its time over each other one's: below 1 is faster. How code
falls on addresses moves a time by as much as a tenth, so each is the median of programs that start at other addresses.
Every compiler must agree on the results. With --ssh the kernels run on an aarch64 Android device, in a directory made
for it and removed after.
"""
import argparse
import math
import statistics
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
FILES = 'compute', 'mixed', 'geometry'
C = ['-std=c11', '-O2', '-ffp-contract=off', '-fno-math-errno', '-Wno-unused']
LOW = ['-fno-vectorize', '-fno-slp-vectorize', '-fno-unroll-loops', '-fno-optimize-sibling-calls', '-fno-builtin-memset',
       '-fno-builtin-memcpy', '-finline-hint-functions']
OFFSETS = 0, 48, 16, 2352, 80, 1104, 32


def run(*args, data=None, timeout=300):
    done = subprocess.run(list(map(str, args)), input=data, capture_output=True, timeout=timeout)
    if done.returncode:
        sys.exit(f'{" ".join(map(str, args))}: exit {done.returncode}\n{(done.stdout + done.stderr).decode(errors="replace")}')
    return done.stdout


def build(options, work, offsets):
    """The programs, as (version, offset) -> path."""
    clang, link, target = ['clang'], ['clang'], 'x86_64-linux'
    if options.ssh:
        clang = ['clang', '--target=aarch64-linux-android35', f'--sysroot={options.ndk / "sysroot"}']
        link = [ROOT / 'out/scarp-driver', *clang[1:]]
        target = 'aarch64-android'
    versions = {'scarp': options.compiler, 'low': LOW, 'O2': []}
    if options.base:
        versions['base'] = options.base
    jobs = [[*clang, '-O2', '-c', HERE / 'main.c', '-o', work / 'main.o']]
    for name, how in versions.items():
        for file in FILES:
            out = work / f'{file}.{name}.o'
            if isinstance(how, list):
                jobs.append([*clang, *C, *how, '-c', HERE / f'{file}.c', '-o', out])
            else:
                jobs.append([how, HERE / f'{file}.scarp', '-o', out, '--no-cache', f'--target={target}'])
    for offset in offsets:
        source = work / f'pad{offset}.s'
        source.write_text(f'.text\n.p2align 6\n.skip {offset}\n.section .note.GNU-stack,"",%progbits\n')
        jobs.append([*clang, '-c', source, '-o', work / f'pad{offset}.o'])
    programs = {(name, offset): work / f'b.{name}.{offset}' for name in versions for offset in offsets}
    links = [[*link, work / f'pad{offset}.o', *(work / f'{file}.{name}.o' for file in FILES), work / 'main.o', '-lm', '-o', path]
             for (name, offset), path in programs.items()]
    with ThreadPoolExecutor(8) as pool:
        list(pool.map(lambda job: run(*job), jobs))
        list(pool.map(lambda job: run(*job), links))
    return programs


def measure(options, work, programs):
    """What each program prints, one program after the other on one processor."""
    mask = f'{1 << options.cpu:x}'
    if not options.ssh:
        return {key: run('taskset', mask, path, options.turns, *options.only).decode() for key, path in programs.items()}
    names = {path.name: key for key, path in programs.items()}
    packed = run('tar', 'cf', '-', '-C', work, *names)
    script = (f'd=$(mktemp -d) && cd "$d" && tar xf - && chmod 700 b.* && for b in {" ".join(names)}; do echo "= $b"; '
              f'taskset {mask} ./$b {options.turns} {" ".join(options.only)} || echo failed; done; cd /; rm -rf "$d"')
    parts = run('ssh', '-T', '-o', 'BatchMode=yes', options.ssh, script, data=packed, timeout=900).decode().split('= ')[1:]
    return {names[part.split('\n', 1)[0]]: part.split('\n', 1)[1] for part in parts}


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--compiler', type=Path, default=ROOT / 'out/scarpc')
    parser.add_argument('--base', type=Path, help='another scarpc to compare with')
    parser.add_argument('--ndk', type=Path, help='toolchains/llvm/prebuilt/HOST of an Android NDK, for its sysroot')
    parser.add_argument('--cpu', type=int, default=4)
    parser.add_argument('--turns', type=int, default=5)
    parser.add_argument('--layouts', type=int, default=3)
    parser.add_argument('--only', type=lambda names: names.split(','), default=[], help='the kernels to run')
    parser.add_argument('--ssh')
    options = parser.parse_args()
    if options.ssh and not options.ndk:
        parser.error('--ssh needs --ndk')
    with tempfile.TemporaryDirectory() as name:
        work = Path(name)
        programs = build(options, work, OFFSETS[:options.layouts])
        printed = measure(options, work, programs)
    if len(printed) != len(programs):
        sys.exit('some programs did not run')
    times, results = {}, {}
    for (version, _), text in printed.items():
        if 'failed' in text.split():
            sys.exit(f'{version} did not run to its end (is processor {options.cpu} in use?)')
        for line in text.splitlines():
            kernel, ms, result = line.split()
            times.setdefault(kernel, {}).setdefault(version, []).append(float(ms))
            results.setdefault(kernel, set()).add(result)
    others = [version for version in ('base', 'low', 'O2') if any(key[0] == version for key in programs)]
    print(f'{"":10}{"ms":>9}' + ''.join(f'{other:>8}' for other in others))
    logs = {other: [] for other in others}
    for kernel, by in times.items():
        middle = {version: statistics.median(values) for version, values in by.items()}
        ratios = [middle['scarp'] / middle[other] for other in others]
        for other, ratio in zip(others, ratios):
            logs[other].append(math.log(ratio))
        print(f'{kernel:10}{middle["scarp"]:9.2f}' + ''.join(f'{ratio:8.2f}' for ratio in ratios))
    print(f'{"mean":10}{"":9}' + ''.join(f'{math.exp(sum(logs[other]) / len(logs[other])):8.2f}' for other in others))
    wrong = [kernel for kernel, found in results.items() if len(found) != 1]
    if wrong:
        sys.exit(f'the results differ: {" ".join(wrong)}')


if __name__ == '__main__':
    main()
