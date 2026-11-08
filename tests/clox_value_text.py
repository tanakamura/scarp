#!/usr/bin/env python3
"""The SCARP clox keeps a string value's text as one slice and still behaves as it did before.

Behaviour: as tests/clox_text_args.py, the candidate VM's stdout, stderr and exit status equal those of the
VM built from the start sources (--start) on the canonical Lox tests (benchmark/ aside), the fixtures and
the run without arguments.

Sources (--sources): chunk::Value has the field text: []const char and no field length; the
compiler's Local and Upvalue keep their fields name: *const char and length: u64.
"""
import argparse
from pathlib import Path
import tempfile

from support import ROOT, BOOTSTRAP
from clox_text_args import CLOX, SKIPPED, build, record_fields, run


def fields(sources, path, record):
    """The fields of R record in sources/path, as name -> type text."""
    return record_fields((sources/path).read_text(), record)


def source_problems(sources):
    problems = []
    value = fields(sources, 'chunk/lib.scarp', 'Value')
    if value is None:
        problems.append('chunk/lib.scarp: no record Value')
    else:
        if value.get('text') != '[]const char':
            problems.append(f'chunk::Value.text is {value.get("text")}; expected []const char')
        if 'length' in value:
            problems.append('chunk::Value still has the field length')
    for record in ('Local', 'Upvalue'):
        found = fields(sources, 'compiler/lib.scarp', record)
        if found is None or found.get('name') != '*const char' or found.get('length') != 'u64':
            problems.append(f'compiler {record} changed: {found}; keep name: *const char and length: u64')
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
    with tempfile.TemporaryDirectory(prefix='clox-value-text-', dir=ROOT/'out') as td:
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
    print(f'clox value text: {len(runs)} runs and the sources checked, {len(failures)} problems')
    return 1 if failures else 0


if __name__ == '__main__':
    raise SystemExit(main())
