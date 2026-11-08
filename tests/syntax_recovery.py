#!/usr/bin/env python3
"""One check reports the syntax errors of every statement and item of a file: the parser resumes at
the next statement, an open bracket is reported where it opens, and uses of a dropped declaration
add no unknown-name errors. Keywords name values, types and fields but not functions; literal
words name nothing."""
import argparse
import json
from pathlib import Path
import tempfile

from support import BOOTSTRAP, run

LAYOUT = """unit recovery

F helper(x: i32) -> i32:
	let y: i32 = (x + 1
	ret y

F spaced(x: i32) -> i32:
    ret x

F other(x: i32) -> i32:
	if x < 0
		ret 0
	if 0 < x < 9:
		ret 1
	ret helper(x)

F third(x: i32) -> i32:
	x += 1
	return x

F main() -> i32 export "main":
	ret other(1) + third(2) + spaced(3)
"""

WORDS = """unit recovery

R Item:
	offset: i64
	label: i32
	array: i64

F apply(offset: i64, attr: i32) -> i64:
	let label: i64 = offset + 1
	let it: Item = zero(Item)
	it.offset = label
	ret it.offset

F offset(x: i64) -> i64:
	ret x

F main() -> i32 export "main":
	let true: i32 = 1
	ret cvt(i32, apply(41, 0))
"""

# Type errors do not stop the checking of a statement: each failing expression is NaT and only the
# expression where it arose is reported (query.md §5).
NAT = """unit nat

F f(x: i64) -> i64:
	let a: i64 = nosuch(1) + other(2)
	let b = bad_name()
	if q() == 1:
		ret b
	ret cvt(i64, zz())

F main() -> i32 export "main":
	ret cvt(i32, f(1))
"""

# After '.', digits are one element index: t.0.1 reads two elements, and an index has no leading zero.
TUPLES = """unit tuples

F first(t: (i64, i64)) -> i64:
	ret t.00

F second(t: ((i64, i64), i64)) -> i64:
	ret t.0.1 + t.1.0
"""

# A static_if branch is read for syntax whether or not it is chosen; an item that fails in a
# branch is dropped alone, and unit is not an item there.
STATIC = """unit statics

static_if true:
	F broken() -> i32:
		ret (1 +
	F kept() -> i32:
		ret 2
	unit other
else:
	F never() -> i32:
		ret 1 2

F user() -> i64:
	ret broken() + kept()
"""
INLINE = """unit inlines

F twice(v: i64) -> i64 attr(inline):
	ret v * 2

F user() -> i64:
	let a = inline twice
	let inline: i64 = 1
	ret inline twice(inline) + a
"""
DATA = """unit shared

V size: i64 = 4 * 2
V name: i64 = "x"
F printf(format: *const char, ..., n: i32) -> i32 extern "printf"
F sum(n: i32, ...) -> i32:
\tret n

F main() -> i32 export "main":
\tlet wmb: i64 = 2
\tmb 1
\tret cvt(i32, size + wmb)
"""
DEFERS = """unit defers

F free(p: *void) extern "free"
F label(n: i64) -> i64:
\tret n
F goto(n: i64) -> i64:
\tret label(n)

F main() -> i32 export "main":
\tlet p: *void = null
\tdefer let q = p
\tdefer ret 1
\tlet defer: i64 = 1
\tdefer free(p)
\tdefer:
\t\tdefer = defer + goto(1)
\tgoto(2)
\tret cvt(i32, defer + 1 2)
"""

CASES = {
    'layout': (LAYOUT, [
        (4, 15, 'E0106', "'(' at 4:15 is not closed before line 5"),
        (8, 1, 'E0201', 'indent with tabs only'),
        (11, 10, 'E0201', "if ends its line with ':'"),
        (13, 11, 'E0201', 'comparisons do not chain'),
        (18, 4, 'E0201', 'SCARP has no +='),
        (19, 2, 'E0201', 'return is written ret'),
    ]),
    'nat': (NAT, [
        (4, 15, 'E0204', 'unknown name nosuch'),
        (4, 27, 'E0204', 'unknown name other'),
        (5, 10, 'E0204', 'unknown name bad_name'),
        (6, 5, 'E0204', 'unknown name q'),
        (8, 15, 'E0204', 'unknown name zz'),
    ]),
    'tuples': (TUPLES, [
        (4, 8, 'E0201', 'an element index is written without leading zeros'),
        (7, 14, 'E0501', 'field requires a record'),
    ]),
    'static': (STATIC, [
        (5, 7, 'E0106', "'(' at 5:7 is not closed before line 6"),
        (8, 2, 'E0201', 'expected an item'),
        (11, 9, 'E0201', 'expected the end of the line'),
    ]),
    'inline': (INLINE, [
        (7, 22, 'E0201', 'inline is written before a call of a function'),
    ]),
    'data': (DATA, [
        (3, 15, 'E0201', 'V takes a scalar literal'),
        (4, 15, 'E0201', 'V takes a scalar literal'),
        (5, 34, 'E0201', '... is the last of the parameters'),
        (6, 15, 'E0201', 'only an extern F takes ...'),
        (11, 5, 'E0201', 'expected the end of the line after mb'),
    ]),
    'defers': (DEFERS, [
        (11, 8, 'E0201', 'defer on one line takes a call or an assignment'),
        (12, 8, 'E0201', 'defer on one line takes a call or an assignment'),
        (18, 25, 'E0201', 'expected'),
    ]),
    'words': (WORDS, [
        (14, 3, 'E0206', 'a function cannot be named offset'),
        (18, 6, 'E0206', 'true is a literal'),
    ]),
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as td:
        for name, (text, expected) in CASES.items():
            path = Path(td)/f'{name}.scarp'
            path.write_text(text)
            r = run(args.compiler, 'check', path, success=False)
            diagnostics = json.loads(r.stderr or r.stdout)['diagnostics']
            got = [(d['line'], d['column'], d['code'], d['message']) for d in diagnostics]
            if len(got) != len(expected) or any((l, c, k) != g[:3] or m not in g[3] for (l, c, k, m), g in zip(expected, got)):
                raise SystemExit(f'{name}: diagnostics differ\n  expected {expected}\n  got {got}')
        # Without the two rejected declarations, keywords as names compile and run.
        words = Path(td)/'words_ok.scarp'
        words.write_text('\n'.join(line for i, line in enumerate(WORDS.splitlines(), 1) if i not in (14, 15, 16, 18)) + '\n')
        run(args.compiler, words, '-o', Path(td)/'words.o')
        run('cc', Path(td)/'words.o', '-o', Path(td)/'words')
        status = run(Path(td)/'words', success=False).returncode
        if status != 42:
            raise SystemExit(f'words: exit {status}, expected 42')
    print('syntax recovery: every statement reports its error, defer on one line takes a call or an assignment, goto and label are names, brackets name their opening, keywords name values but not functions, '
          'element indexes are digits after a dot, '
          'each type error is reported once where it arose')


if __name__ == '__main__':
    main()
