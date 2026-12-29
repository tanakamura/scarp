#!/usr/bin/env python3
"""The warnings of scarpc (docs/user_guide/writing.md): what has one and what has none, that they stop nothing, that a build
from the cache repeats them, and that scarpc fmt writes the parentheses one asks for. Also the hints of common errors."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
HEAD = 'unit e\nF t() -> (u8, u8) extern "t"\nF f(a: u32, b: u32, n: usize, c: u8, i: i32) -> u32 export "f":\n\t'
GROUPING, DIFFERENCE = 'W0601', 'W0602'

# A statement, and the code of its warning.
WARNINGS = [
    ('let z = n + 15 & a', GROUPING),
    ('let z = a & n + 15', GROUPING),
    ('let z = a - b << 2', GROUPING),
    ('let z = a << 2 * b', GROUPING),
    ('let z = n | 1 + a', GROUPING),
    ('let z = a | b ^ n', GROUPING),
    ('let z = a * b & 7 + a', GROUPING),
    ('let z = (n + 15) & a', None),
    ('let z = n + (15 & a)', None),
    ('let z = n << 3 | n >> 5', None),
    ('let z = a ^ a << 13', None),
    ('let z = a * b + n - 1', None),
    ('let z = a & b | n', None),
    ('let z = n & 1 == 0', None),
    ('if a - b < 100:\n\t\tret 1', DIFFERENCE),
    ('if n > (a - c):\n\t\tret 1', DIFFERENCE),
    ('let z = a - b != b', DIFFERENCE),
    ('let z = a - b == 0', None),
    ('let z = cvt(u32, a - b) < 100', None),
    ('let z = cvt(usize, a) - b < 100', None),
    ('let z = n - a < 100', None),
    ('let z = c - 48 < 10', None),
    ('let z = c - \'0\' < 10', None),
    ('let z = i - i < 10', None),
]

# A statement, and what the error says.
ERRORS = [
    ('let z: u8 = c + 1', 'write cvt(u8, ...)'),
    ('let z: i64 = n', 'write cvt(i64, ...)'),
    ('let z: *const char = "abc"', 'its pointer is .data'),
    ('let z = n & ~15', 'it is -16'),
    ('let (p, q, r) = t()', '3 names for a tuple of 2 elements'),
    ('let (p, q) = a', 'mismatch [V2-tuple-let]'),
    ('let (p) = t()', 'two elements or more'),
    ('let (p, p) = t()', 'p is named twice'),
    ("let z = 'ab'", 'a character is one byte'),
    ("let z = ''", 'a character is one byte'),
    ("let z = 'a", 'unterminated character'),
    ("let z: bool = 'a'", 'mismatch'),
    ('let z = uninit(u32)', 'uninit(T) is for an array or a record'),
    ('let z = uninit(*u8)', 'uninit(T) is for an array or a record'),
    ('let z = uninit([4]u32)[0]', 'only as the value of a let'),
    ('let z = zero([4]u32)\n\tz = uninit([4]u32)', 'only as the value of a let'),
    ('let z = (uninit([4]u32), a)', 'only as the value of a let'),
    ('let z: [5]u32 = uninit([4]u32)', 'mismatch'),
    ('let z = uninit(4)', 'expected a type'),
]


def run(compiler, *args):
    p = subprocess.run([str(compiler), *map(str, args)], capture_output=True, text=True)
    return p.returncode, json.loads(p.stderr)['diagnostics'] if p.stderr else [], p.stdout


def code_of(path):
    binary = path.with_suffix('.text')
    subprocess.run(['objcopy', '-O', 'binary', '--only-section=.text', path, binary], check=True)
    return binary.read_bytes()


def warns(compiler, work, number, statement, code):
    path = work/f'w{number}.scarp'
    path.write_text(HEAD + statement + '\n\tret 0\n')
    status, found, _ = run(compiler, 'check', path)
    assert status == 0 and [(d['code'], d['severity'], d['line']) for d in found] == ([(code, 'warning', 4)] if code else []), (statement, found)
    # fmt changes the text, not the meaning, and what it writes has no warning of the grouping.
    objects = [work/f'w{number}.o', work/f'w{number}.fmt.o']
    assert run(compiler, path, '-o', objects[0], '--no-cache')[1] == found, statement
    text = run(compiler, 'fmt', path)[2]
    path.write_text(text)
    assert run(compiler, 'fmt', path)[2] == text, statement
    status, after, _ = run(compiler, path, '-o', objects[1], '--no-cache')
    assert status == 0 and GROUPING not in [d['code'] for d in after], (statement, text)
    assert code_of(objects[0]) == code_of(objects[1]), statement


def fails(compiler, work, number, statement, message):
    path = work/f'e{number}.scarp'
    path.write_text(HEAD + statement + '\n\tret 0\n')
    status, found, _ = run(compiler, 'check', path)
    assert status == 1 and len(found) == 1 and found[0]['severity'] == 'error' and message in found[0]['message'], (statement, found)


def cached(compiler, work):
    path = work/'cached.scarp'
    clean = 'F g(n: usize) -> usize export "g":\n\tret n\n'
    path.write_text(HEAD + 'let z = n + 15 & a\n\tif a - b < 100:\n\t\tret 1\n\tret 0\n' + clean)
    builds = [run(compiler, path, '-o', work/f'cached{i}.o', '--cache-dir', work/'cache', '--jobs', jobs) for i, jobs in enumerate((1, 4, 1))]
    assert [d['code'] for d in builds[0][1]] == [GROUPING, DIFFERENCE] and builds[0] == builds[1] == builds[2], builds
    plain = subprocess.run([compiler, 'check', path, '--diagnostic-format=plain'], capture_output=True, text=True)
    assert plain.returncode == 0 and f'{path}:4:10: warning W0601: ' in plain.stderr, plain.stderr


def names(compiler, work):
    """refs finds a name that a let of a tuple gives."""
    path = work/'names.scarp'
    path.write_text(HEAD + "let (p, q) = t()\n\tret cvt(u32, p + p * q)\n")
    for subject, found in ((f'{path}:4:7', 3), (f'{path}:4:10', 2), (f'{path}:5:15', 3), ('q', 2)):
        out = subprocess.run([compiler, 'refs', path, subject], capture_output=True, text=True).stdout
        assert f'refs: {found} found' in out, (subject, out)


def filled(compiler, work):
    """--fill-uninit writes 0xA5 over what uninit leaves, of every size, and has cache entries of its own."""
    sizes = [1, 2, 3, 7, 8, 9, 43, 64, 65, 400]
    functions = ''.join(f"""F f{n}() -> isize:
	let a = uninit([{n}]u8)
	let left: isize = 0
	let i: usize = 0
	while i < {n}:
		if a[i] == 0xA5:
			left = left + 1
		i = i + 1
	ret left - {n}
""" for n in sizes)
    path, program = work/'filled.scarp', work/'filled'
    path.write_text(f'unit e\n{functions}F main(argc: i32, argv: **char) -> i32 export "main":\n\tret cvt(i32, ' + ' | '.join(f'f{n}()' for n in sizes) + ')\n')
    texts = []
    for i, fill in enumerate(([], ['--fill-uninit'], [], ['--fill-uninit'])):
        built = run(compiler, path, '-o', work/f'filled{i}.o', '--cache-dir', work/'fill-cache', *fill)
        assert built[0] == 0, built
        texts.append(code_of(work/f'filled{i}.o'))
    assert texts[0] == texts[2] != texts[1] == texts[3]
    subprocess.run(['cc', work/'filled1.o', '-o', program], check=True)
    assert subprocess.run([program]).returncode == 0
    text = 'unit e\n\nF f(uninit: usize) -> usize:\n\tlet a = uninit([4]u8)\n\ta[0] = 1\n\tret uninit\n'
    path.write_text(text)
    assert run(compiler, 'fmt', path)[2] == text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    compiler = parser.parse_args().compiler.resolve()
    with tempfile.TemporaryDirectory(prefix='warnings-') as directory, ThreadPoolExecutor(8) as pool:
        work = Path(directory)
        jobs = [pool.submit(cached, compiler, work), pool.submit(names, compiler, work), pool.submit(filled, compiler, work)]
        jobs += [pool.submit(warns, compiler, work, i, *case) for i, case in enumerate(WARNINGS)]
        jobs += [pool.submit(fails, compiler, work, i, *case) for i, case in enumerate(ERRORS)]
        for job in jobs:
            job.result()
    print(f'warnings: {len(WARNINGS)} statements, {len(ERRORS)} errors with their hints, the cache, fmt, refs and --fill-uninit PASS')


if __name__ == '__main__':
    main()
