#!/usr/bin/env python3
"""Debug requests of scarpc debug (docs/iter2/debug_server.md): address -> nodes and frame,
node -> instructions or fates, a trap per check, backtraces of core files, binaries matched by
bytes; a source fragment's code belongs to its module."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP

MAIN = """unit p

source util

F main() -> i32 export "main":
\tlet first: i64 = twice(20)
\tlet second: i64 = first + 2
\tret cvt(i32, second)
"""
UTIL = """unit

F twice(x: i64) -> i64:
\tret x * 2
"""
TRAP = """unit p

F pick(index: u64) -> i32:
\tlet values: [2]i32 = zero([2]i32)
\tlet first: i32 = values[index / 4]
\tlet picked: i32 = values[index]
\tret cvt(i32, first + picked)

F main() -> i32 export "main":
\tlet at: u64 = 5
\tret pick(at)
"""

LOOP = """unit p

F scan(limit: u64) -> i32:
\tlet values: [4]i32 = zero([4]i32)
\tlet i: u64 = 0
\tlet sum: i32 = 0
\twhile i < limit:
\t\tlet x: i32 = values[i * 2]
\t\tsum = cvt(i32, sum + x)
\t\ti = i + 1
\tret sum

F main() -> i32 export "main":
\tret scan(9)
"""

LEAF = """unit p

F get(s: []i32, i: u64) -> i32:
\tret s[i]

F main() -> i32 export "main":
\tlet values = []i32{1, 2}
\tret get(values, 7)
"""

INLINE = """unit p

V start: u64 = 4

F at(s: []i64, i: u64) -> i64 attr(inline):
\tlet k: u64 = i + 1
\tret s[k]

F get(s: []i64, i: u64) -> i64 attr(inline):
\tlet base: i64 = 100
\tret base + inline at(s, i)

F main() -> i32 export "main":
\tlet s = []i64{1, 2}
\tlet n: u64 = start
\tlet plain: i64 = get(s, 0)
\tret cvt(i32, plain + inline get(s, n))
"""


def at(path, text, needle):
    """file:line:column of the first needle in text."""
    offset = text.index(needle)
    line = text.count('\n', 0, offset) + 1
    return f'{path}:{line}:{offset - text.rfind(chr(10), 0, offset)}'


def debug(compiler, work, op, *args):
    """One scarpc debug request on the program of src; its result."""
    result = subprocess.run([compiler, 'debug', '--json', 'src', op, *args], cwd=work, capture_output=True, timeout=60)
    return json.loads(result.stdout)['results'][0]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--runner', type=Path, default=ROOT/'out/scarp-run')
    args = parser.parse_args()
    compiler, runner = args.compiler.resolve(), args.runner.resolve()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='debug-server-', dir=ROOT/'out') as td:
        work = Path(td)
        (work/'src').mkdir()
        (work/'src/main.scarp').write_text(MAIN)
        (work/'src/util.scarp').write_text(UTIL)
        subprocess.run([compiler, work/'src/main.scarp', '-o', work/'p.o'], check=True)
        subprocess.run(['cc', '-no-pie', work/'p.o', '-o', work/'p'], check=True)
        assert subprocess.run([work/'p']).returncode == 42
        r = debug(compiler, work, 'instructions', '--at', 'twice', '--binary', 'p')
        assert r['ok'], r
        code = r['instructions']
        second = at('src/main.scarp', MAIN, 'let second')
        # A function's instructions start with its prologue and hold its body's nodes. A leaf that needs no frame
        # (scarpc v1: it calls nothing and keeps nothing on the stack) has none: its code runs at the caller's
        # rsp, with the CFA rsp+8 throughout, and returns with ret alone.
        framed = code[0]['instruction'] == 'push rbp'
        assert code[0]['role'] == ('prologue' if framed else 'code'), code[0]
        assert code[0]['function'] == 'twice' and code[0]['function_offset'] == 0, code[0]
        multiply = [c for c in code if c.get('kind') == 'Binary']
        epilogue = [c['instruction'] for c in code if c['role'] == 'epilogue']
        assert multiply and epilogue and (framed or epilogue == ['ret']), code

        # The address of an instruction gives back its node and the frame there.
        here = debug(compiler, work, 'locate', '--binary', 'p', '--address', str(multiply[0]['address']))
        let_code = debug(compiler, work, 'instructions', '--at', second, '--binary', 'p')
        assert here['function'] == 'twice' and here['origins'][0]['at'] == multiply[0]['at'], here
        assert here['frame']['return_address'] == '[CFA-8]', here
        if framed:
            after_push = debug(compiler, work, 'locate', '--function', 'twice', '--offset', '1')
            assert here['frame']['cfa'] == '*(rbp-8)+16', here
            assert [(l['name'], l['in_scope']) for l in here['frame']['locals']] == [('x', True)], here
            assert after_push['frame']['cfa'] == 'rsp+16' and 'locals' not in after_push['frame'], after_push
        else:
            assert here['frame']['cfa'] == 'rsp+8' and 'locals' not in here['frame'], here

        # Inside main, a let is out of scope in its own initializer and in scope after it.
        inside_let = debug(compiler, work, 'locate', '--binary', 'p', '--address', str(let_code['instructions'][0]['address']))
        scopes = {l['name']: l['in_scope'] for l in inside_let['frame']['locals']}
        assert scopes == {'first': True, 'second': False}, inside_let

        # A node without instructions tells why; the callee of a direct call is resolved at compile time.
        callee = at('src/main.scarp', MAIN, 'twice(20)')
        r = debug(compiler, work, 'instructions', '--at', callee)
        assert r['instructions'] == [] and any('direct call' in f for f in r['fates']), r

        # After the source changes on disk the binary no longer holds the session's program.
        for name in ('main.scarp', 'util.scarp'):
            path = work/'src'/name
            path.write_text(path.read_text().replace('x * 2', 'x * 3'))
        r = debug(compiler, work, 'locate', '--binary', 'p', '--address', str(multiply[0]['address']))
        assert r['code'] == 'BINARY_MISMATCH', r
        traps(compiler, work)
        leaf(compiler, work, runner)
        values(compiler, work, runner)
        inline(compiler, work, runner)
    print('debug server: address -> nodes and frame, node -> instructions and fates, a trap per check, '
          'backtrace, values, scarp-run, source fragments, binary mismatch and inline expansion passed')


def traps(compiler, work):
    """Each check has its own trap, so a trapping pc names the check; a backtrace of a core file
    of a position-independent executable walks from it through the callers."""
    work = work/'trap'
    (work/'src').mkdir(parents=True)
    (work/'src/main.scarp').write_text(TRAP)
    subprocess.run([compiler, work/'src/main.scarp', '-o', work/'p.o'], check=True)
    # A position-independent executable: the process loads it away from its link addresses.
    subprocess.run(['cc', '-pie', work/'p.o', '-o', work/'p'], check=True)
    code = debug(compiler, work, 'instructions', '--at', 'pick')['instructions']
    checks = [c for c in code if c['role'] == 'check']
    trapping = [c for c in code if c['role'] == 'trap']
    # Two bounds checks (of indexes the compiler does not know), each with its own ud2 after the function's body.
    assert len(checks) == 2 and [c['instruction'] for c in trapping] == ['ud2', 'ud2'], code
    assert [c['at'] for c in checks] == [c['at'] for c in trapping], code
    if shutil.which('gdb') is None:
        print('debug server: no gdb; backtrace of a core file not checked')
        return
    subprocess.run(['gdb', '-batch', '-ex', 'run', '-ex', 'gcore core', 'p'], cwd=work, check=True,
                   capture_output=True, timeout=60)
    r = debug(compiler, work, 'backtrace', '--binary', 'p', '--core', 'core')
    frames = r['frames']
    assert [f['function'] for f in frames] == ['pick', 'main'], r
    trap, call = frames
    assert trap['instruction'] == 'ud2' and trap['origins'][0]['role'] == 'trap', trap
    assert trap['origins'][0]['at'] == checks[1]['at'] and 'index' in trap['origins'][0]['text'], trap
    assert {l['name']: l['in_scope'] for l in trap['locals']} == {'index': True, 'values': True, 'first': True, 'picked': False}, trap
    assert call['instruction'].startswith('call') and call['origins'][0]['kind'] == 'Call', call
    assert 'outside' in r, r
    # The core's load bias moves the addresses of every request; without it they are link addresses.
    moved = debug(compiler, work, 'locate', '--binary', 'p', '--core', 'core', '--address', str(trap['address']))
    linked = debug(compiler, work, 'instructions', '--at', 'pick', '--binary', 'p')
    linked_trap = [c for c in linked['instructions'] if c['role'] == 'trap'][1]
    assert moved['origins'] == trap['origins'] and linked_trap['at'] == checks[1]['at'], r
    assert int(trap['address'], 16) - int(linked_trap['address'], 16) >= 0x1000, (trap, linked_trap)



def leaf(compiler, work, runner):
    """A trap in a function without a frame: the backtrace finds its caller through the CFA rsp+8 (rbp is the
    caller's), and scarp-run reports both frames."""
    if shutil.which('gdb') is None:
        return
    work = work/'leaf'
    (work/'src').mkdir(parents=True)
    (work/'src/main.scarp').write_text(LEAF)
    subprocess.run([compiler, work/'src/main.scarp', '-o', work/'p.o'], check=True)
    subprocess.run(['cc', '-no-pie', work/'p.o', '-o', work/'p'], check=True)
    subprocess.run(['gdb', '-batch', '-ex', 'run', '-ex', 'gcore core', 'p'], cwd=work, check=True,
                   capture_output=True, timeout=60)
    r = debug(compiler, work, 'backtrace', '--binary', 'p', '--core', 'core')
    frames = r['frames']
    assert [f['function'] for f in frames] == ['get', 'main'], r
    trap, call = frames
    assert trap['instruction'] == 'ud2' and trap['origins'][0]['text'] == 's[i]', trap
    assert call['instruction'].startswith('call') and call['origins'][0]['kind'] == 'Call', call
    here = debug(compiler, work, 'values', '--binary', 'p', '--core', 'core')
    assert {v['text']: v.get('value') for v in here['values']}.get('i') in (None, '7'), here
    result = subprocess.run([runner, '--entry', 'src', './p'], cwd=work, capture_output=True, text=True,
                            env=dict(os.environ, SCARPC=str(compiler)), timeout=60)
    assert result.returncode == 128 + 4 and 'get+0x' in result.stderr and 'main+0x' in result.stderr, result.stderr


def values(compiler, work, runner):
    """The results of the expressions a frame has evaluated, from a core: the current statement's
    by default, and none from an earlier pass of a loop; scarp-run reports them when a check traps.
    Optimized code may lose a value (docs/user_guide/debugging.md): a value shown is right, one may be missing."""
    if shutil.which('gdb') is None:
        return
    work = work/'values'
    (work/'src').mkdir(parents=True)
    (work/'src/main.scarp').write_text(LOOP)
    subprocess.run([compiler, work/'src/main.scarp', '-o', work/'p.o'], check=True)
    subprocess.run(['cc', work/'p.o', '-o', work/'p'], check=True)
    subprocess.run(['gdb', '-batch', '-ex', 'run', '-ex', 'gcore core', 'p'], cwd=work, check=True,
                   capture_output=True, timeout=60)
    env = dict(os.environ)
    loop = at('src/main.scarp', LOOP, 'while')
    r = debug(compiler, work, 'values', '--binary', 'p', '--core', 'core')
    here = {v['text']: v.get('value') for v in r['values']}
    # The third pass (i = 2) traps on index 4.
    expected = {'values': None, 'i * 2': '4', 'i': '2'}
    assert all(text in expected and value == expected[text] for text, value in here.items()), r
    # The index the check failed on is the last result computed: it is there.
    assert here.get('i * 2') == '4', r
    whole = debug(compiler, work, 'values', '--at', loop, '--binary', 'p', '--core', 'core')
    caller = debug(compiler, work, 'values', '--binary', 'p', '--core', 'core', '--frame', '1')
    texts = [v['text'] for v in whole['values']]
    # The condition's i of this pass; the increments of the earlier passes are not results of this one.
    assert texts.count('i') <= 2 and not any('+' in t for t in texts), whole
    assert caller['function'] == 'main' and caller['values'] == [], caller

    # scarp-run runs the program, writes its core when a check traps and reports what scarpc debug finds.
    result = subprocess.run([runner, '--entry', 'src', './p'], cwd=work, capture_output=True, text=True,
                            env=dict(env, SCARPC=str(compiler)), timeout=60)
    assert result.returncode == 128 + 4, result
    assert 'SIGILL' in result.stderr and 'scan+0x' in result.stderr, result.stderr
    assert 'i * 2 = ' not in result.stderr or 'i * 2 = 4' in result.stderr, result.stderr
    result = subprocess.run([runner, 'sh', '-c', 'echo out; exit 3'], cwd=work, capture_output=True, text=True, timeout=60)
    assert (result.returncode, result.stdout, result.stderr) == (3, 'out\n', ''), result

def calls(assembly):
    """The functions each function of -S output calls directly, by their source names, in order."""
    lines = assembly.split('\n')
    names, label, out = {}, None, {}
    for line in lines:
        if line.startswith('.set "'):
            name, target = line[len('.set "'):].split('", ')
            names[target] = name
    for line in lines:
        if line.startswith('.Lscarp_fn_') and line.endswith(':'):
            label = names[line[:-1]]
            out[label] = []
        elif ' # call ' in line and label:
            target = line.split(' # call ')[1].strip()
            out[label].append(names.get(target, target))
    return out


def inline(compiler, work, runner):
    """An inline call is expanded, not called: the -S code of its caller has no call of the callee, while a
    call written without inline still calls it. A trap in an expansion shows a frame per expansion."""
    work = work/'inline'
    (work/'src').mkdir(parents=True)
    (work/'src/main.scarp').write_text(INLINE)
    subprocess.run([compiler, '-S', work/'src/main.scarp', '-o', work/'p.s'], check=True)
    found = calls((work/'p.s').read_text())
    assert found['root::main'] == ['root::get'] and found['root::get'] == [], found
    assert not any('root::at' in c for c in found.values()), found
    subprocess.run([compiler, work/'src/main.scarp', '-o', work/'p.o'], check=True)
    subprocess.run(['cc', '-no-pie', work/'p.o', '-o', work/'p'], check=True)
    if shutil.which('gdb') is None:
        return
    subprocess.run(['gdb', '-batch', '-ex', 'run', '-ex', 'gcore core', 'p'], cwd=work, check=True,
                   capture_output=True, timeout=60)
    r = debug(compiler, work, 'backtrace', '--binary', 'p', '--core', 'core')
    frames = r['frames'][:3]
    assert [f.get('inlined') for f in frames] == ['at', 'get', None], r
    assert {f['function'] for f in frames} == {'main'} and len({f['address'] for f in frames}) == 1, r
    assert [f['origins'][0]['text'] for f in frames] == ['s[k]', 'inline at(s, i)', 'inline get(s, n)'], r
    assert [f['origins'][0]['at'] for f in frames] == [at('src/main.scarp', INLINE, 's[k]'),
                                                      at('src/main.scarp', INLINE, 'inline at'),
                                                      at('src/main.scarp', INLINE, 'inline get')], r
    names = [sorted(l['name'] for l in f['locals']) for f in frames]
    assert names == [['i', 'k', 's'], ['base', 'i', 's'], ['n', 'plain', 's']], r
    here = debug(compiler, work, 'values', '--binary', 'p', '--core', 'core')
    assert {v['text']: v.get('value') for v in here['values']}.get('k') == '5', here
    result = subprocess.run([runner, '--entry', 'src', './p'], cwd=work, capture_output=True, text=True,
                            env=dict(os.environ, SCARPC=str(compiler)), timeout=60)
    assert result.returncode == 128 + 4 and '[inlined at]' in result.stderr and '[inlined get]' in result.stderr, result.stderr


if __name__ == '__main__':
    main()
