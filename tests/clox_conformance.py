#!/usr/bin/env python3
"""The SCARP clox behaves like the reference C clox on the canonical Lox tests.

Each test's stdout, stderr and exit status must equal the C clox's. benchmark/ (timing output),
scanning/ and expressions/ (earlier chapters; the canonical runner skips them for clox) are not
compared. clock() must return processor time in seconds, and the VM's embedded assertions pass.
"""
import argparse
from pathlib import Path
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP

CLOX = ROOT/'examples/clox'
SKIPPED = ('benchmark', 'scanning', 'expressions')
CLOCK = '''var start = clock();
var sum = 0;
for (var i = 0; i < 3000000; i = i + 1) { sum = sum + i; }
var elapsed = clock() - start;
print elapsed > 0;
print elapsed < 100;
'''


def run(command, timeout=20):
    try:
        r = subprocess.run(list(map(str, command)), capture_output=True, timeout=timeout)
        return r.returncode, r.stdout, r.stderr
    except subprocess.TimeoutExpired:
        return 'timeout', b'', b''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--vm', type=Path, help='built SCARP clox; built from examples/clox/scarp when omitted')
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--show', type=int, default=20, help='mismatches to print')
    args = parser.parse_args()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='clox-conformance-', dir=ROOT/'out') as td:
        work = Path(td)
        reference = work/'clox'
        subprocess.run(['cc', '-std=c99', '-O1', '-o', reference, *sorted((CLOX/'reference/c').glob('*.c'))], check=True)
        vm = args.vm
        if vm is None:
            vm = work/'scarp-vm'
            sources = [CLOX/'scarp/main.scarp']
            subprocess.run([args.compiler.resolve(), *sources, '-o', work/'vm.o'], check=True)
            subprocess.run(['cc', '-no-pie', work/'vm.o', '-lm', '-o', vm], check=True)
        vm = vm.resolve()
        failures = []
        status, out, err = run([vm])
        if status != 0:
            failures.append(('embedded assertions', f'exit {status}', err.decode(errors='replace')[-300:]))
        (work/'clock.lox').write_text(CLOCK)
        status, out, err = run([vm, work/'clock.lox'])
        if (status, out) != (0, b'true\ntrue\n'):
            failures.append(('clock()', f'exit {status}', out.decode(errors='replace') + err.decode(errors='replace')))
        tests = [p for p in sorted((CLOX/'reference/test').rglob('*.lox'))
                 if p.relative_to(CLOX/'reference/test').parts[0] not in SKIPPED]
        for test in tests:
            expected, actual = run([reference, test]), run([vm, test])
            if expected != actual:
                name = str(test.relative_to(CLOX/'reference/test'))
                parts = [f'{label}: expected {e!r} got {a!r}' for label, e, a in
                         zip(('exit', 'stdout', 'stderr'), expected, actual) if e != a]
                failures.append((name, '; '.join(p[:300] for p in parts), ''))
        for name, detail, extra in failures[:args.show]:
            print(f'MISMATCH {name}: {detail} {extra}'.rstrip())
        print(f'clox conformance: {len(tests)} canonical tests and 2 checks, {len(failures)} mismatches')
        return 1 if failures else 0


if __name__ == '__main__':
    raise SystemExit(main())
