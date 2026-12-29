#!/usr/bin/env python3
"""Functions of thousands of lines: compiling them takes time and memory in proportion, not more and more for each line.

large.py [--compiler out/scarpc] [--lines N] [--seed SEED-COMPILER] [--show]

Each shape is one function of so many lines, made here. A compile over the limits fails; they are far above what one
takes (--show), and far below what it took where a pass walked the whole function for each loop, block or variable. With
--seed the programs run too, and must do what the seed's do. The kernels of tests/bench, some of them large functions in
use elsewhere, must give what their C gives.
"""
import argparse
import os
import random
import resource
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from support import BOOTSTRAP, ROOT, run

TARGETS = 'x86_64-linux', 'aarch64-linux', 'wasm32'
SECONDS, MEGABYTES = 8, 1200
HEAD = 'F f(m: *u64, x: u64) -> u64 export "f":'
VARIABLES = [f'\tlet v{i} = x + {i}' for i in range(20)]
RESULT = '\tret ' + ' ^ '.join(f'v{i}' for i in range(20))


def straight(n, r):
    """Arithmetic over three variables."""
    lines = [f'\t{r.choice("abc")} = ({r.choice("abc")} {r.choice("+^*")} {r.choice("abc")}) + {r.randrange(1000)}' for _ in range(n)]
    return ['\tlet a = x', '\tlet b = x * 3', '\tlet c = x ^ 5', *lines, '\tret a ^ b ^ c']


def lets(n, r):
    """A new variable on each line, used near and far: more live at once than there are registers."""
    lines = [f'\tlet v{i} = v{r.randrange(max(0, i - 300), i)} * {r.randrange(3, 99)} + v{r.randrange(i)}' for i in range(1, n)]
    return ['\tlet v0 = x', *lines, f'\tret v{n - 1}']


def ifs(n, r):
    """One branch after the other."""
    out = list(VARIABLES)
    for i in range(n // 4):
        a, b, c, d = (r.randrange(20) for _ in range(4))
        out += [f'\tif v{a} > v{b}:', f'\t\tv{c} = v{c} / 3 + m[{i}]', '\telse:', f'\t\tv{d} = v{d} * 7 + {i}']
    return [*out, RESULT]


def cases(n, r):
    """An interpreter: a loop around a long chain of cases."""
    out = ['\tlet s = x', '\tlet t: u64 = 1', '\tlet k: usize = 0', '\twhile k < 1000:', f'\t\tlet c = (m[k] ^ s) % {n}']
    for i in range(n // 4):
        out += [f'\t\t{"el" if i else ""}if c == {i * 3}:', f'\t\t\ts = s * {i + 3} + t', f'\t\t\tm[{i}] = s', f'\t\t\tt = t ^ s >> {i % 60}']
    return [*out, '\t\tk = k + 1', '\tret s ^ t']


def loops(n, r):
    """One loop after the other."""
    out = ['\tlet s = x']
    for i in range(n // 6):
        out += [f'\tlet i{i}: usize = 0', f'\twhile i{i} < {i % 50 + 2}:', f'\t\ts = s * 31 + m[i{i} + {i}]',
                f'\t\tif s & 7 == {i % 8}:', f'\t\t\tm[i{i}] = s', f'\t\ti{i} = i{i} + 1']
    return [*out, '\tret s']


def nest(n, r):
    """Branches inside branches."""
    out = ['\tlet s = x']
    for i in range(n // 2):
        out += ['\t' * (1 + i % 60) + f'if m[{i}] > s:', '\t' * (2 + i % 60) + f's = s + m[{i + 1}]']
    return [*out, '\tret s']


def calls(n, r):
    """Values kept over calls."""
    lines = ['\tv{} = g(v{}, v{})'.format(*(r.randrange(20) for _ in range(3))) for _ in range(n)]
    return [*VARIABLES, *lines, RESULT]


def memory(n, r):
    """Loads and stores."""
    lines = ['\tm[{}] = m[{}] + m[{}] ^ x'.format(*(r.randrange(500) for _ in range(3))) for _ in range(n)]
    return [*lines, '\tret m[3]']


def slots(n, r):
    """Variables whose address is taken."""
    out = []
    for i in range(n // 3):
        out += [f'\tlet a{i} = x + {i}', f'\tlet p{i} = &a{i}', f'\t*p{i} = *p{r.randrange(max(0, i - 40), i + 1)} * 3 + a{i}']
    return [*out, f'\tret *p{n // 3 - 1}']


def terms(n, r):
    """One expression over all the lines."""
    return ['\tret (x +', *(f'\t\tm[{r.randrange(500)}] * {r.randrange(1, 99)} {r.choice("+-^")}' for _ in range(n)), '\t\t1)']


def floats(n, r):
    """Floating-point variables."""
    out = [f'\tlet v{i} = cvt(f64, x) + {i}.5' for i in range(24)]
    for _ in range(n):
        a, b, c, d = (r.randrange(24) for _ in range(4))
        out.append(f'\tv{a} = v{b} * 0.5 + v{c} * 0.25 - v{d} * 0.125')
    return [*out, '\tlet s = ' + ' + '.join(f'v{i}' for i in range(24)), '\tret cvt(u64, cvt(i64, s * 1000.0))']


SHAPES = straight, lets, ifs, cases, loops, nest, calls, memory, slots, terms, floats
MAIN = '''
F g(a: u64, b: u64) -> u64:
	if a == b:
		ret g(a + 1, b * 5)
	ret a * 3 + (b ^ (a >> 7))

F printf(format: *const char, ...) -> i32 extern "printf"

F calloc(count: usize, size: usize) -> *void extern "calloc"

F main(argc: i32, argv: **char) -> i32 export "main":
	let m = ptrcast(*u64, calloc(65536, 8))
	let i: usize = 0
	while i < 65536:
		m[i] = cvt(u64, i) * 11400714819323198485 >> 40
		i = i + 1
	let r = f(m, 12345)
	let h: u64 = 0
	i = 0
	while i < 65536:
		h = h * 31 + m[i]
		i = i + 1
	printf("%llu %llu\\n\\0".data, r, h)
	ret 0
'''


def compiled(compiler, source, out, *options):
    """Compile within the limits; the seconds and the megabytes it took."""
    def limit():
        resource.setrlimit(resource.RLIMIT_CPU, (SECONDS, SECONDS))
    with open(out.with_suffix('.err'), 'w+') as errors:
        child = subprocess.Popen([compiler, source, '-o', out, '--no-cache', *options], stdout=errors, stderr=errors, preexec_fn=limit)
        _, status, used = os.wait4(child.pid, 0)
        child.returncode = os.waitstatus_to_exitcode(status)
        errors.seek(0)
        assert child.returncode == 0, f'{source.name} {options}: exit {child.returncode} after {used.ru_utime:.1f}s {errors.read()[:160]}'
    return used.ru_utime, used.ru_maxrss // 1024


def kernels(compiler, work):
    """The results of the kernels of tests/bench in SCARP and in C."""
    bench = ROOT / 'tests/bench'
    files = 'compute', 'mixed', 'geometry'
    run('cc', '-O1', '-c', bench / 'main.c', '-o', work / 'main.o')
    for file in files:
        run(compiler, bench / f'{file}.scarp', '-o', work / f'{file}.scarp.o', '--no-cache')
        run('cc', '-std=c11', '-O2', '-ffp-contract=off', '-w', '-c', bench / f'{file}.c', '-o', work / f'{file}.c.o')
    results = []
    for which in 'scarp', 'c':
        run('cc', work / 'main.o', *(work / f'{file}.{which}.o' for file in files), '-lm', '-o', work / which)
        results.append([line.split()[::2] for line in run(work / which, 1).stdout.decode().splitlines()])
    assert results[0] == results[1], [pair for pair in zip(*results) if pair[0] != pair[1]]
    return len(results[0])


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--lines', type=int, default=6000)
    parser.add_argument('--seed', type=Path)
    parser.add_argument('--show', action='store_true')
    options = parser.parse_args()
    compiler = options.compiler.resolve()
    with tempfile.TemporaryDirectory() as name, ThreadPoolExecutor(4) as pool:
        work = Path(name)
        for shape in SHAPES:
            body = '\n'.join([HEAD, *shape(options.lines, random.Random(7))])
            (work / f'{shape.__name__}.scarp').write_text(f'unit large\n\n{body}\n{MAIN}')

        failed = []

        def one(job):
            shape, target = job
            source = work / f'{shape.__name__}.scarp'
            try:
                seconds, megabytes = compiled(compiler, source, work / f'{shape.__name__}.{target}.o', f'--target={target}')
                assert megabytes <= MEGABYTES, f'{shape.__name__} {target}: {megabytes} MB'
            except AssertionError as error:
                failed.append(str(error))
                return 0, 0
            return seconds, megabytes

        def same(shape):
            texts = []
            for which in compiler, options.seed.resolve():
                path = work / f'{shape.__name__}.{len(texts)}.o'
                run(which, work / f'{shape.__name__}.scarp', '-o', path, '--no-cache')
                run('cc', path, '-o', path.with_suffix(''))
                texts.append(run(path.with_suffix('')).stdout)
            assert texts[0] == texts[1], f'{shape.__name__}: {texts}'

        jobs = [(shape, target) for shape in SHAPES for target in TARGETS]
        took = dict(zip(jobs, pool.map(one, jobs)))
        if options.seed and not failed:
            list(pool.map(same, SHAPES))
        count = 0 if failed else kernels(compiler, work)
    if options.show:
        for shape in SHAPES:
            print(f'{shape.__name__:9}' + '  '.join('{:6.2f}s {:5}M'.format(*took[shape, target]) for target in TARGETS))
    if failed:
        sys.exit('\n'.join(failed))
    print(f'large functions: {len(SHAPES)} shapes of {options.lines} lines on {len(TARGETS)} targets, {count} kernels as in C PASS')


if __name__ == '__main__':
    main()
