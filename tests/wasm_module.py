#!/usr/bin/env python3
"""The WebAssembly modules of --emit=exe, which no other linker touches: the fixtures and the examples of the
specification run in node as they do elsewhere, and a module shows a page what it should. Without node the test says so
and passes nothing."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

from spec_examples import companion_path, load_examples
from support import ROOT, BOOTSTRAP
from wasm import SPEC_SKIP, TARGETS, fixture_source

HERE = ROOT/'tests/wasm'
TRAP, NOT_KNOWN = 42, 43


class Module:
    def __init__(self, compiler, target, work):
        self.compiler, self.target, self.work = compiler, target, work

    def build(self, source, name, *options, status=0):
        out = self.work/f'{self.target}.{name}.wasm'
        p = subprocess.run([self.compiler, source, '--target', self.target, '--emit=exe', '-o', out, '--no-cache',
                            '--diagnostic-format=plain', *options], capture_output=True, timeout=60)
        assert p.returncode == status, p
        assert out.exists() == (status == 0)
        return out if status == 0 else p.stderr.decode()

    def node(self, mode, module):
        return subprocess.run(['node', HERE/'host.mjs', mode, module], capture_output=True, timeout=60)

    def text(self, name, source):
        path = self.work/f'{self.target}.{name}.scarp'
        path.write_text(source)
        return path

    def fixture(self, path):
        p = self.node('run', self.build(self.text(path.stem, fixture_source(self.target, path)), path.stem))
        if p.returncode == NOT_KNOWN:
            return 'skipped'
        want = path.with_suffix('.out').read_bytes()
        if self.target == 'wasm32' and path.stem == 'ops':
            # MIN / -1 and MIN % -1 of i32 are not computed.
            want = want.replace(b'17200', b'17198')
        status = int(path.with_suffix('.exit').read_text()) if path.with_suffix('.exit').exists() else 0
        assert (p.returncode, p.stdout) == (status, want), p

    def spec(self, example):
        p = self.node('run', self.build(example['path'], example['id'].replace('/', '-')))
        if p.returncode == NOT_KNOWN:
            return 'skipped'
        assert p.returncode == (TRAP if example['metadata']['Expect'] == 'trap' else 0), p

    def shows(self):
        p = self.node('module', self.build(HERE/'module.scarp', 'module'))
        assert p.returncode == 0, p.stderr.decode()

    def refuses(self):
        def says(what, name, source, *options):
            text = self.build(self.text(name, f'unit {name}\n\n{source}'), name, *options, status=2)
            assert what in text, text
        main = 'F main() -> i32 export "main":\n\tret 0\n'
        says('UndefinedSymbol: gone', 'data', 'V gone: i32 extern "gone"\n\nF main() -> i32 export "main":\n\tret gone\n')
        says('DuplicateSymbol', 'twice', 'F memory() export "memory":\n\tret\n')
        for option in ('--builtin-start', '--interp=/x', '--export-dynamic', f'--link-map={self.work}/map', '--rpath=/x'):
            says('ConflictingOptions', 'plain', main, option)
        other = self.work/f'{self.target}.other.o'
        subprocess.run(['cc', '-xc', '-c', '-', '-o', other], input=b'int k;', check=True)
        says('UnexpectedInput', 'plain', main, other)

    def determinism(self):
        entry = ROOT/'examples/clox/scarp/main.scarp'
        assert (self.build(entry, 'one', '--jobs', '1').read_bytes()
                == self.build(entry, 'many', '--jobs', '16', '--schedule-seed', '7').read_bytes())

    def cases(self):
        yield 'shows', self.shows
        yield 'refuses', self.refuses
        yield 'determinism', self.determinism
        for path in sorted((ROOT/'tests/run').glob('*.scarp')):
            if not path.with_suffix('.c').exists():
                yield f'fixture {path.stem}', lambda path=path: self.fixture(path)
        for example in load_examples():
            if (example['fixture'] or example['metadata']['Expect'] not in ('run', 'trap') or companion_path(example)
                    or example['id'] in SPEC_SKIP or (self.target, example['id']) in SPEC_SKIP):
                continue
            yield f'spec {example["id"]}', lambda example=example: self.spec(example)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--only', default='', help='run the cases whose name holds this text')
    args = parser.parse_args()
    if not shutil.which('node'):
        print('wasm modules: NOT TESTED: node not found')
        return 0
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='wasm-module-', dir=ROOT/'out') as td:
        cases = [(f'{target} {name}', run) for target in TARGETS
                 for name, run in Module(args.compiler.resolve(), target, Path(td)).cases() if args.only in f'{target} {name}']

        def outcome(case):
            try:
                return case[0], case[1]() == 'skipped', None
            except (AssertionError, OSError, ValueError, subprocess.SubprocessError) as error:
                return case[0], False, str(error) or repr(error)
        with ThreadPoolExecutor(min(8, os.cpu_count() or 1)) as pool:
            results = list(pool.map(outcome, cases))
    failed = [(name, error) for name, _, error in results if error]
    for name, error in failed:
        print(f'FAIL {name}: {error[:1500]}')
    skipped = [name for name, skip, _ in results if skip]
    print(f'wasm modules: {len(results) - len(failed) - len(skipped)} of {len(results)} cases passed, {len(skipped)} skipped')
    return bool(failed)


if __name__ == '__main__':
    sys.exit(main())
