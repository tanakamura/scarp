#!/usr/bin/env python3
"""The SCARP clox runs programs that outgrow fixed-size VM tables, as the C clox does.

Each generated program exceeds one table of a fixed-capacity VM (globals, strings,
closures and upvalues, instances and fields, classes, methods and bound methods,
the value stack); its stdout, stderr and exit status must equal the C clox's.
The canonical Lox tests must keep their C clox stdout and exit status (stderr is
not compared here), and the VM's embedded assertions must pass.
"""
import argparse
from pathlib import Path
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP

CLOX = ROOT/'examples/clox'


def programs():
    """name -> Lox source; each outgrows one fixed table and fits the C clox's limits."""
    out = {}
    # Few constants: the SCARP clox keeps one constant table for the whole program.
    out['globals'] = (''.join(f'var g{i} = true;\n' for i in range(80)) +
                      'g70 = false;\nprint g0;\nprint g64;\nprint g70;\nprint g79;\n')
    out['strings'] = 'var s = "";\nfor (var i = 0; i < 2000; i = i + 1) { s = s + "x"; }\nprint s;\n'
    out['closures'] = ('fun counter() { var c = 0; fun inc() { c = c + 1; return c; } return inc; }\n'
                       'var total = 0;\nfor (var i = 0; i < 300; i = i + 1) { var f = counter(); total = total + f() + f(); }\n'
                       'print total;\n')
    out['instances'] = ('class Node { init(v, next) { this.v = v; this.next = next; } }\n'
                        'var head = nil;\nfor (var i = 1; i <= 1000; i = i + 1) { head = Node(i, head); }\n'
                        'var sum = 0;\nwhile (head != nil) { sum = sum + head.v; head = head.next; }\nprint sum;\n')
    out['classes'] = ('var total = 0;\nfor (var i = 0; i < 300; i = i + 1) {\n'
                      '  class C { m() { return 1; } n() { return 2; } }\n'
                      '  var b = C().m;\n  total = total + b() + C().n();\n}\nprint total;\n')
    locals_ = ''.join(f'  var a{i} = {i};\n' for i in range(50))
    out['stack'] = ('fun deep(n) {\n' + locals_ + '  if (n == 0) return a49;\n  return deep(n - 1) + a1;\n}\n'
                    'print deep(60);\n')
    return out


def run(command, timeout=60):
    try:
        r = subprocess.run(list(map(str, command)), capture_output=True, timeout=timeout)
        return r.returncode, r.stdout, r.stderr
    except subprocess.TimeoutExpired:
        return 'timeout', b'', b''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--vm', type=Path, help='built SCARP clox; built from examples/clox/scarp when omitted')
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    args = parser.parse_args()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='clox-capacity-', dir=ROOT/'out') as td:
        work = Path(td)
        reference = work/'clox'
        subprocess.run(['cc', '-std=c99', '-O1', '-o', reference, *sorted((CLOX/'reference/c').glob('*.c'))], check=True)
        vm = args.vm
        if vm is None:
            vm = work/'scarp-vm'
            subprocess.run([args.compiler.resolve(), CLOX/'scarp/main.scarp', '-o', work/'vm.o'], check=True)
            subprocess.run(['cc', '-no-pie', work/'vm.o', '-lm', '-o', vm], check=True)
        vm = vm.resolve()
        failures = []
        status, _, err = run([vm])
        if status != 0:
            failures.append(f'embedded assertions: exit {status} {err.decode(errors="replace")[-200:]}')
        for name, source in programs().items():
            path = work/f'{name}.lox'
            path.write_text(source)
            expected, actual = run([reference, path]), run([vm, path])
            assert expected[0] == 0, (name, 'the C clox must run this program', expected)
            if expected != actual:
                detail = '; '.join(f'{label}: expected {str(e)[:120]} got {str(a)[:120]}' for label, e, a in
                                   zip(('exit', 'stdout', 'stderr'), expected, actual) if e != a)
                failures.append(f'{name}: {detail}')
        tests = sorted((CLOX/'reference/test').rglob('*.lox'))
        tests = [t for t in tests if t.relative_to(CLOX/'reference/test').parts[0] not in ('benchmark', 'scanning', 'expressions')]
        for test in tests:
            expected, actual = run([reference, test], 20), run([vm, test], 20)
            if expected[:2] != actual[:2]:
                failures.append(f'canonical {test.relative_to(CLOX/"reference/test")}: exit/stdout differ '
                                f'(expected {expected[0]} {expected[1][:80]!r}, got {actual[0]} {actual[1][:80]!r})')
        for failure in failures[:20]:
            print('MISMATCH', failure)
        print(f'clox capacity: {len(programs())} capacity programs, {len(tests)} canonical tests, {len(failures)} mismatches')
        return 1 if failures else 0


if __name__ == '__main__':
    raise SystemExit(main())
