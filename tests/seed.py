#!/usr/bin/env python3
"""The seed (bootstrap/go) has what docs/language_v2 adds, but for machine instructions, intrinsics and vectors: the
fixtures of it run as they do from scarpc, both refuse the same programs with the same diagnostics, and both print the
sources back alike."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ['mmio', 'pointer_address', 'strings', 'tuple_let']
HEAD = '''unit e
F t() -> (u8, u8) extern "t"
F g(a: u32) -> u32 attr(inline):
	ret a
F f(a: u32, n: usize, c: u8, p: *u32, q: *const u32, r: *(u8, u8)) -> u32 export "f":
	'''

# Statements of version 2 that are errors.
ERRORS = [
    'let (x, y, z) = t()', 'let (x, y) = a', 'let (x) = t()', 'let (x, x) = t()', 'let (x, y) = nothing', 'let () = t()',
    'let (x, y) = nothing\n\tlet z: bool = x', 'let (x, y, z) = t()\n\tlet w: bool = a', 'let (x, y): (u8, u8) = t()',
    'let (x, _) = t()\n\tlet z: bool = x', 'let (_, _) = t()\n\tlet z = _',
    "let z = 'ab'", "let z = ''", "let z = 'a", "let z = '\\q'", "let z: bool = 'a'", "let z: u8 = -'a'", 'let z = "\\\'"',
    'let z = ptrcast(*u8, -1)', 'let z = ptrcast(*u8, a)', 'let z = ptrcast(*u8, 1.5)', 'let z = ptrcast(*fn() -> void, p)', 'let z = ptrcast(*u32, &g)', 'let z = ptrcast(*fn() -> void, a)', 'let z = ptrcast(fn() -> void, n)',
    'let z = "a\tb"', 'let z = "a\x1bb"', 'let z = "\u202e"', 'let z = "\u0085"', 'let z = "\udcff"', 'let z = "あ\udce3\udc81"', 'let z = "\\e"',
    "let z = 'あ'", "let z: bool = 'é'", 'let z: bool = "日本"', 'let z = "日本" + 1', 'ret [', 'ret [n]', 'ret [] = 1', 'ret []u8{1, 2}',
    'defer ret []u8{1}',
    'mmio_read(a)', 'mmio_read(r)', 'mmio_read()', 'mmio_read(p, a)', 'mmio_write(p)', 'mmio_write(q, a)', 'mmio_write(p, n)',
    'let z = inline mmio_read(p)', 'let z: bool = mmio_read(p)', 'let z = mmio_write(p, a)', 'mmio_read(nothing)', 'let z = &mmio_read',
]

# Statements that are not, and how fmt writes them where it changes them.
GOOD = [
    ("let z = c == 'a' || c == '\\'' || c == '\"' || c == '\\x7f' || c == '#'", None),
    ("let z: i8 = -'a'", None),
    ('let (x, _) = t()', None), ('let (x,y)=(a,n)', 'let (x, y) = (a, n)'),
    ('let z = n + 15 & n', 'let z = n + (15 & n)'), ('let z = n | (n ^ n)', None), ('let z = (n * n) + n', 'let z = n * n + n'),
    ('let z = (n + 15) & n', None), ('let z = n << 3 | n >> 5', None),
    ('mmio_read(q)', None), ('mmio_write(p, mmio_read(q))', None), ('let z = ptrcast(*u32, 0xFEE00000)', None),
    ('let z = ptrcast(*u32, n * 4)', None), ('let z = ptrcast(*fn(i32) -> void, 1)', 'let z = ptrcast(*fn(i32), 1)'), ('let z = ptrcast(*fn(i32), n)', None),
    ('let z = "日本語 é 🎉\\r\\n"', None), ("let z: u8 = '\\r'", None), ('let ret = zero([4]u32)\n\tret[1] = 3\n\tret[n] = ret[1]', None),
]


def run(*args):
    return subprocess.run([str(a) for a in args], capture_output=True, text=True)


def fixture(seed, work, name):
    source, objects = ROOT/f'tests/run/{name}.scarp', work/f'{name}.o'
    p = run(seed, source, '-o', objects)
    assert p.returncode == 0, p.stderr
    subprocess.run(['cc', objects, '-lm', '-o', work/name], check=True)
    assert run(work/name).stdout == (ROOT/f'tests/run/{name}.out').read_text(), name


def diagnostics(compiler, path):
    """The errors, without the hints and the spelling of a type, which scarpc words better."""
    found = [d for d in json.loads(run(compiler, 'check', path).stderr)['diagnostics'] if d['severity'] == 'error']
    return [(d['code'], d['line'], d['column'], d['message'] if '[V2-' in d['message'] else '') for d in found]


def errors(seed, compiler, work, number, statement):
    path = work/f'e{number}.scarp'
    path.write_bytes((HEAD + statement + '\n\tret 0\n').encode(errors='surrogateescape'))
    found, wanted = diagnostics(seed, path), diagnostics(compiler, path)
    assert found and found == wanted, (statement, found, wanted)


def good(seed, compiler, work, number, statement, written):
    path = work/f'g{number}.scarp'
    path.write_text(HEAD + statement + '\n\tret 0\n')
    assert not diagnostics(seed, path) and not diagnostics(compiler, path), (statement, diagnostics(seed, path))
    text = run(seed, 'fmt', path).stdout
    assert text == run(compiler, 'fmt', path).stdout and f'\t{written or statement}\n' in text, (statement, text)


# A program of modules, where use binds several names; and uses that are errors.
MODULES = {
    'main.scarp': """unit main

mod b
use b::{One, two as deux, three}
use b::x::{four}
use b::{x}

F main() -> i32 export "main":
	let o = One{n: 1}
	ret cvt(i32, o.n + deux() + three() + four() + x::four())
""",
    'b/lib.scarp': """unit b

pub mod x

pub R One:
	n: i64

pub F two() -> i64:
	ret 2

pub F three() -> i64:
	ret 3
""",
    'b/x/lib.scarp': """unit x

use super::{two}
use super::super::{main as start}

pub F four() -> i64:
	ret two() + 2
"""}
USES = [
    'use b::{}', 'use b::{One', 'use b::{One two}', 'use b::{x::four}', 'use b::{*}', 'use b::{,}', 'use {b}', 'use b:: {One}', 'use b::{One} as c',
    'use nope::{p, q, r}', 'use b::One::{a}', 'use b::{nope, One}', 'use b::{One, One}', 'use b::{true}', 'use b::{super}', 'pub use b::{One}',
    'use super::{b}', 'use self::{b}',
]


def uses(seed, compiler, work):
    top = work/'modules'
    for name, text in MODULES.items():
        (top/name).parent.mkdir(parents=True, exist_ok=True)
        (top/name).write_text(text)
    main = top/'main.scarp'
    counts = []
    for each in seed, compiler:
        assert run(each, main, '-o', work/'modules.o').returncode == 0
        subprocess.run(['cc', work/'modules.o', '-o', work/'modules.out'], check=True)
        assert run(work/'modules.out').returncode == 14
        # What fmt writes is what it reads: these are written so.
        assert all(run(each, 'fmt', top/name).stdout == text for name, text in MODULES.items())
        counts.append(run(each, 'refs', main, 'two').stdout.count(' Use '))
    assert counts == [2, 2], counts
    long = top/'long.scarp'
    long.write_text('unit long\nuse b::{\n' + ',\n'.join(f'a_name_{i}' + ' as c' * (i % 7 == 0) for i in range(40)) + ',\n}\n')
    text = run(seed, 'fmt', long).stdout
    assert text == run(compiler, 'fmt', long).stdout and 5 < text.count('\n') < 10 and max(map(len, text.split('\n'))) <= 117, text
    long.write_text(text)
    assert run(compiler, 'fmt', long).stdout == text
    for use in USES:
        main.write_text(f'unit main\nmod b\n{use}\nF main() -> i32 export "main":\n\tret 0\n')
        found = diagnostics(seed, main)
        assert len(found) == 1 and found == diagnostics(compiler, main), (use, found, diagnostics(compiler, main))


def own(seed, work):
    """A program's own mmio_read is that."""
    path = work/'own.scarp'
    path.write_text('unit main\nF mmio_read(a: i32) -> i32:\n\tret cvt(i32, a + 1)\nF main() -> i32 export "main":\n\tret mmio_read(6)\n')
    assert run(seed, path, '-o', work/'own.o').returncode == 0
    subprocess.run(['cc', work/'own.o', '-o', work/'own'], check=True)
    assert run(work/'own').returncode == 7


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--seed', type=Path, required=True)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    seed, compiler = args.seed.resolve(), args.compiler.resolve()
    with tempfile.TemporaryDirectory(prefix='seed-') as directory, ThreadPoolExecutor(8) as pool:
        work = Path(directory)
        jobs = [pool.submit(own, seed, work), pool.submit(uses, seed, compiler, work)] + [pool.submit(fixture, seed, work, name) for name in FIXTURES]
        jobs += [pool.submit(errors, seed, compiler, work, i, s) for i, s in enumerate(ERRORS)]
        jobs += [pool.submit(good, seed, compiler, work, i, *g) for i, g in enumerate(GOOD)]
        failed = [repr(job.exception()) for job in jobs if job.exception()]
    if failed:
        raise SystemExit('\n'.join(failed))
    print(f'seed: {len(FIXTURES)} fixtures, {len(ERRORS) + len(USES)} errors and {len(GOOD)} statements as in scarpc PASS')


if __name__ == '__main__':
    main()
