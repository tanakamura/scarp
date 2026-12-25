#!/usr/bin/env python3
"""scarpc refs and stmt (docs/user_guide/query.md): the uses of a name by resolution and the statement at
a position, named by file:line:column; scarpc fmt prints every source back unchanged."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP

SOURCE = '''# Arithmetic helper.
unit m

F add(x: i64, y: i64) -> i64:
\tret x + y

F main() -> i32 export "main":
\tlet add_count: i64 = 1
\tret cvt(i32, add(40, 2) + add_count)
'''

MODS_MAIN = '''unit mods

mod util

F base() -> i64:
\tret 2

F main() -> i32 export "main":
\tret cvt(i32, util::base() + base())
'''
MODS_UTIL = '''unit util

pub F base() -> i64:
\tret 40
'''

NAMES = '''unit names

R P:
\tx: i64
\ty: i64

F f(n: i64) -> i64:
\tlet y: i64 = 1
\tdo:
\t\tlet z: i64 = 2
\t\tret z + y

F main() -> i32 export "main":
\tlet p: P = P{x: 1, y: 2}
\tret cvt(i32, f(p.x) + p.y)
'''

STATIC = '''unit statics

C LEVEL = 2

static_if LEVEL == 1:
\tF level() -> i64:
\t\tret 1
else:
\tF level() -> i64:
\t\tret LEVEL

F main() -> i32 export "main":
\tret cvt(i32, level())
'''

DATA = '''unit counts

V hits: i64 = 1 export "hits"

F bump():
\thits = hits + 1
\tmb
'''

INLINE = '''unit inlines

F twice(v: i64) -> i64 attr(inline):
\tret v * 2

F main() -> i32 export "main":
\tlet inline: i64 = 21
\tret cvt(i32, inline twice(inline))
'''


def ask(compiler, work, *args):
    result = subprocess.run([compiler, *args[:1], '--json', *args[1:]], cwd=work, capture_output=True, text=True, timeout=60)
    reply = json.loads(result.stdout)
    return reply['results'][0] if 'results' in reply else reply, result.returncode


def kinds(result):
    return [f['kind'] for f in result['found']]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='query-', dir=ROOT/'out') as td:
        work = Path(td)
        (work/'m.scarp').write_text(SOURCE)

        # refs: by resolution, so add_count and the comment's text are not uses of add.
        r, status = ask(compiler, work, 'refs', 'm.scarp', 'add')
        assert status == 0 and [f['at'] for f in r['found']] == ['m.scarp:4:3', 'm.scarp:9:15'], r
        r, status = ask(compiler, work, 'refs', 'm.scarp', 'no_such_name')
        assert status == 1 and r['code'] == 'UNKNOWN_SYMBOL', r
        # A position names the node there; stmt marks the statement holding it among its neighbours.
        r, _ = ask(compiler, work, 'refs', 'm.scarp', 'm.scarp:9:15')
        assert kinds(r) == ['Func (declaration)', 'Name'], r
        r, status = ask(compiler, work, 'stmt', 'm.scarp', 'm.scarp:9:20', '--before', '1')
        assert status == 0 and r['kind'] == 'Ret' and r['text'].splitlines()[-1].startswith('>     9'), r
        assert r['text'].splitlines()[0].startswith('      8'), r
        plain = subprocess.run([compiler, 'stmt', 'm.scarp', 'm.scarp:5'], cwd=work, capture_output=True, text=True, timeout=60)
        assert plain.returncode == 0 and '>     5  \tret x + y' in plain.stdout, plain

        # Modules: a path tells same-named declarations apart.
        (work/'mods/util').mkdir(parents=True)
        (work/'mods/main.scarp').write_text(MODS_MAIN)
        (work/'mods/util/lib.scarp').write_text(MODS_UTIL)
        r, _ = ask(compiler, work, 'refs', 'mods', 'base')
        assert r['code'] == 'AMBIGUOUS_SYMBOL' and 'root::util::base' in r['message'], r
        r, _ = ask(compiler, work, 'refs', 'mods', 'util::base')
        assert kinds(r) == ['Func (declaration)', 'Name'], r

        # Same-named locals are apart; a name no declaration has names the one parameter, field or
        # local so called.
        (work/'names.scarp').write_text(NAMES)
        r, _ = ask(compiler, work, 'refs', 'names.scarp', 'z')
        assert kinds(r) == ['Let (declaration)', 'Name'], r
        r, _ = ask(compiler, work, 'refs', 'names.scarp', 'names.scarp:4:2')
        assert kinds(r) == ['param (declaration)', 'field_init', 'Field'], r
        r, _ = ask(compiler, work, 'refs', 'names.scarp', 'y')
        assert r['code'] == 'AMBIGUOUS_SYMBOL' and 'in f' in r['message'], r

        # static_if: a name finds the declaration of the chosen branch, and a C without a type is
        # used where its name stands for its literal.
        (work/'statics.scarp').write_text(STATIC)
        r, _ = ask(compiler, work, 'refs', 'statics.scarp', 'level')
        assert [f['at'] for f in r['found']] == ['statics.scarp:9:4', 'statics.scarp:13:15'], r
        r, _ = ask(compiler, work, 'refs', 'statics.scarp', 'LEVEL')
        assert [f['at'] for f in r['found']] == ['statics.scarp:3:3', 'statics.scarp:5:11', 'statics.scarp:10:7'], r

        # A V the program defines is a name like an extern V; a fence is a statement.
        (work/'counts.scarp').write_text(DATA)
        r, _ = ask(compiler, work, 'refs', 'counts.scarp', 'hits')
        assert [f['at'] for f in r['found']] == ['counts.scarp:3:3', 'counts.scarp:6:2', 'counts.scarp:6:9'], r
        r, _ = ask(compiler, work, 'refs', 'counts.scarp', 'hits')
        assert [f['kind'] for f in r['found']] == ['Data (declaration)', 'Name', 'Name'], r
        r, _ = ask(compiler, work, 'stmt', 'counts.scarp', 'counts.scarp:7')
        assert (r['kind'], r['at']) == ('Fence', 'counts.scarp:7:2'), r

        # An inline call refers to its callee; inline before a name is not a name itself.
        (work/'inlines.scarp').write_text(INLINE)
        r, _ = ask(compiler, work, 'refs', 'inlines.scarp', 'twice')
        assert [f['at'] for f in r['found']] == ['inlines.scarp:3:3', 'inlines.scarp:8:22'], r
        r, _ = ask(compiler, work, 'refs', 'inlines.scarp', 'inline')
        assert [f['at'] for f in r['found']] == ['inlines.scarp:7:6', 'inlines.scarp:8:28'], r

        # Printing a program reproduces it; a source the grammar rejects (Syntax: reject) has nothing to print.
        checked = 0
        for path in sorted((ROOT/'examples').rglob('*.scarp')) + sorted((ROOT/'tests/data').rglob('*.scarp')):
            if '# Syntax: reject\n' in path.read_text():
                continue
            result = subprocess.run([compiler, 'fmt', path], capture_output=True)
            assert result.returncode == 0 and result.stdout == path.read_bytes(), path
            checked += 1
    print(f'scarpc refs and stmt: positions, modules, static_if, inline, data, fences and resolution passed; {checked} sources print back unchanged')


if __name__ == '__main__':
    main()
