#!/usr/bin/env python3
"""The SCARP clox passes text as string slices and still behaves as it did before.

Behaviour: the candidate VM's stdout, stderr and exit status equal those of the VM built from the
start sources (--start) on every canonical Lox test except benchmark/ (timing output), on the
fixtures, and when run without arguments (the embedded assertions).

Sources (--sources): no string literal has a field taken, as "text".data or "text".len: a literal is
passed or bound whole, so no length is counted by hand. The functions that receive a message or a
word take it as one []const char parameter and have no *const char parameter.
"""
import argparse
import re
from pathlib import Path
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP

CLOX = ROOT/'examples/clox'
SKIPPED = ('benchmark',)
TEXT_FUNCTIONS = ('report_parse_error', 'report_scan_error', 'report_call_error', 'match_word', 'verify', 'rejects')


def run(command, timeout=20):
    try:
        r = subprocess.run(list(map(str, command)), capture_output=True, timeout=timeout)
        return r.returncode, r.stdout, r.stderr
    except subprocess.TimeoutExpired:
        return 'timeout', b'', b''


def build(compiler, sources, work, name):
    vm = work/name
    subprocess.run([compiler, sources/'main.scarp', '-o', work/f'{name}.o'], check=True)
    subprocess.run(['cc', '-no-pie', work/f'{name}.o', '-lm', '-o', vm], check=True)
    return vm


LITERAL_FIELD = re.compile(r'"(?:[^"\\]|\\.)*"\.(?:data|len)\b')
FUNCTION = re.compile(r'^(?:pub )?F (\w+)\((.*?)\)', re.M)


def record_fields(text, record):
    """The fields of R record: (or pub R record:) in a SCARP file, as name -> type text, or None."""
    lines = text.splitlines()
    for i, line in enumerate(lines):
        if re.match(rf'^(?:pub )?R {record}\b.*:$', line):
            out = {}
            for field in lines[i+1:]:
                if not field.startswith('\t'):
                    break
                name, _, typ = field.strip().partition(':')
                out[name.strip()] = typ.strip()
            return out
    return None


def source_problems(sources):
    problems = []
    for path in sorted(sources.rglob('*.scarp')):
        name = path.relative_to(sources)
        text = path.read_text()
        for number, line in enumerate(text.splitlines(), 1):
            if not line.lstrip().startswith('#') and (m := LITERAL_FIELD.search(line)):
                problems.append(f'{name}:{number}: a field of a string literal is taken: {m.group(0)}')
        for function, params in FUNCTION.findall(text):
            if function in TEXT_FUNCTIONS and ('*const char' in params or '[]const char' not in params):
                problems.append(f'{name}: {function} takes ({params}); expected one []const char parameter '
                                'for the text and no *const char parameter')
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--vm', type=Path, help='built SCARP clox; built from --sources when omitted')
    parser.add_argument('--start', type=Path, required=True, help='the clox sources as the task started')
    parser.add_argument('--sources', type=Path, default=CLOX/'scarp')
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--show', type=int, default=20, help='mismatches to print')
    args = parser.parse_args()
    failures = source_problems(args.sources)
    (ROOT/'out').mkdir(exist_ok=True)
    compiler = args.compiler.resolve()
    with tempfile.TemporaryDirectory(prefix='clox-text-args-', dir=ROOT/'out') as td:
        work = Path(td)
        start = build(compiler, args.start.resolve(), work, 'start-vm')
        vm = args.vm.resolve() if args.vm else build(compiler, args.sources.resolve(), work, 'scarp-vm')
        tests = [p for p in sorted((CLOX/'reference/test').rglob('*.lox'))
                 if p.relative_to(CLOX/'reference/test').parts[0] not in SKIPPED]
        fixtures = sorted((args.start/'fixtures').glob('*.lox'))
        runs = [('embedded assertions', [])] + [(str(p.relative_to(CLOX)), [p]) for p in tests] + \
               [(str(p.relative_to(args.start)), [p]) for p in fixtures]
        for name, extra in runs:
            expected, actual = run([start, *extra]), run([vm, *extra])
            if expected != actual:
                parts = [f'{label}: expected {e!r} got {a!r}' for label, e, a in
                         zip(('exit', 'stdout', 'stderr'), expected, actual) if e != a]
                failures.append(f'{name}: ' + '; '.join(p[:300] for p in parts))
    for failure in failures[:args.show]:
        print(f'MISMATCH {failure}')
    print(f'clox text arguments: {len(runs)} runs and the sources checked, {len(failures)} problems')
    return 1 if failures else 0


if __name__ == '__main__':
    raise SystemExit(main())
