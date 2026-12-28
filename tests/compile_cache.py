#!/usr/bin/env python3
"""The compile cache: after each
edit of a small program, a build that takes from the cache gives the object of a build with --no-cache,
--verify-cache finds every saved fragment equal to the one its Body makes again, and the functions whose
Body runs (red, in --task-log) are those the edit reaches. Only scarpc v1 has the cache (make test)."""
import argparse
from pathlib import Path
import os
import re
import subprocess
import tempfile

from support import ROOT

MAIN = '''unit cache_test

mod lib

C SCALE = 3

R Pair:
	a: i64
	b: i64

F add(x: i64, y: i64) -> i64:
	ret x + y

F twice(x: i64) -> i64 attr(inline):
	ret x * SCALE

F use_inline(x: i64) -> i64:
	ret inline twice(x) + 1

F sum(p: *Pair) -> i64:
	ret add(p.a, p.b)

F main() -> i32 export "main":
	let p = Pair{a: 2, b: 5}
	ret cvt(i32, sum(&p) + use_inline(4) + lib::value())
'''
LIB = '''unit lib

pub F value() -> i64:
	ret 10
'''
FUNCTIONS = {'root::add', 'root::twice', 'root::use_inline', 'root::sum', 'root::main', 'root::lib::value'}

# (what the edit is, the file, the text replaced, its replacement, the functions that turn red, the exit code)
EDITS = [
    ('nothing', 'main.scarp', '', '', set(), 30),
    ('a comment line above the declarations', 'main.scarp', 'mod lib\n', 'mod lib\n\n# A comment.\n', set(), 30),
    ('the body of add', 'main.scarp', 'ret x + y\n', 'ret y + x\n', {'root::add'}, 30),
    ('a parameter name of add: its type stays, so its callers stay green', 'main.scarp',
     'F add(x: i64, y: i64) -> i64:\n\tret y + x\n', 'F add(u: i64, y: i64) -> i64:\n\tret y + u\n', {'root::add'}, 30),
    ('the constant an inline body reads', 'main.scarp', 'C SCALE = 3', 'C SCALE = 4', {'root::twice', 'root::use_inline'}, 34),
    ('the inline body', 'main.scarp', 'ret x * SCALE\n', 'ret SCALE * x\n', {'root::twice', 'root::use_inline'}, 34),
    ('a body in another module', 'lib/lib.scarp', 'ret 10\n', 'ret 11\n', {'root::lib::value'}, 35),
    ('a field of a record (its literal too): every Body reads the types', 'main.scarp',
     ['\tb: i64\n', 'Pair{a: 2, b: 5}'], ['\tb: i64\n\tc: i64\n', 'Pair{a: 2, b: 5, c: 0}'], FUNCTIONS, 35),
]


def run(compiler, entry, *extra):
    return subprocess.run([compiler, entry, *map(str, extra)], cwd=ROOT, capture_output=True, timeout=120)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(dir=ROOT/'out') as tmp:
        work = Path(tmp)
        (work/'lib').mkdir()
        (work/'main.scarp').write_text(MAIN)
        (work/'lib/lib.scarp').write_text(LIB)
        cache = ['--cache-dir', work/'cache']
        entry = work/'main.scarp'
        built = run(args.compiler, entry, '-o', work/'first.o', *cache)
        assert built.returncode == 0, built.stderr.decode()
        for what, name, old, new, red, code in EDITS:
            source = work/name
            text = source.read_text()
            for o, n in zip(old, new) if isinstance(old, list) else [(old, new)]:
                assert o in text, (what, o)
                text = text.replace(o, n, 1)
            source.write_text(text)
            plain = run(args.compiler, entry, '-o', work/'plain.o', '--no-cache')
            cached = run(args.compiler, entry, '-o', work/'cached.o', '--task-log', work/'log.txt', *cache)
            assert plain.returncode == 0 and cached.returncode == 0, (what, plain.stderr.decode(), cached.stderr.decode())
            assert (work/'plain.o').read_bytes() == (work/'cached.o').read_bytes(), f'{what}: the cached build differs'
            got = {m.group(1) for m in re.finditer(r' body (\S+) .* red ', (work/'log.txt').read_text())}
            assert got == red, f'{what}: red {sorted(got)}, expected {sorted(red)}'
            verified = run(args.compiler, entry, '-o', work/'verified.o', '--verify-cache', *cache)
            assert verified.returncode == 0, (what, verified.stderr.decode())
            assert (work/'verified.o').read_bytes() == (work/'plain.o').read_bytes(), what
            linked = subprocess.run(['cc', work/'cached.o', '-o', work/'program'], capture_output=True)
            assert linked.returncode == 0, linked.stderr.decode()
            ran = subprocess.run([work/'program'])
            assert ran.returncode == code, (what, ran.returncode, code)
        # A cache directory that does not exist yet is made, with what is above it.
        for name, extra, env in (('given', ['--cache-dir', work/'given/deep/cache'], {}), ('xdg', [], {'XDG_CACHE_HOME': str(work/'xdg/deep')})):
            for color in ('red', 'green'):
                p = subprocess.run([args.compiler, entry, '-o', work/'made.o', '--task-log', work/'log.txt', *extra], capture_output=True, env={**os.environ, **env})
                assert p.returncode == 0, p.stderr.decode()
                colors = set(re.findall(r' body \S+ .* (red|green) ', (work/'log.txt').read_text()))
                assert colors == {color}, (name, colors)
    print(f'compile cache: {len(EDITS)} edits rebuild what they reach and give the object of --no-cache')


if __name__ == '__main__':
    main()
