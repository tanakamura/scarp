#!/usr/bin/env python3
"""The WebAssembly targets: programs compiled for wasm32 and wasm64, linked with C by clang and wasm-ld and run by
wasmtime. Without those tools the test says so and passes nothing: make test runs it only where they are."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from fractions import Fraction
import math
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import sys
import tempfile

from spec_examples import companion_path, load_examples
from support import ROOT, BOOTSTRAP

HERE = ROOT/'tests/wasm'
TARGETS = ('wasm32', 'wasm64')
CFLAGS = ('-O1', '-w', '-nostdlib', '-fno-builtin', f'-I{HERE}/include')
LINK = ('-nostdlib', '-Wl,--no-entry', '-Wl,-z,stack-size=1048576', '-Wl,--fatal-warnings')

# Spec examples that need what the target or the small C library of the test does not have. A returns_twice call is
# checked by rejected().
SPEC_SKIP = {
    'attributes/ok-0': 'setjmp', 'attributes/ok-1': 'setjmp', 'memory/ok-4': 'threads', 'memory/ok-6': 'threads',
    'symbols-and-calls/ok-3': 'snprintf of %g; abi.scarp calls a ... function',
    ('wasm32', 'memory/ng-1'): 'u32 is usize', ('wasm32', 'types-and-memory/ok-5'): 'a usize of 8 bytes',
    ('wasm32', 'types-and-memory/ok-9'): 'u64 is usize'}


class Failure(Exception):
    pass


def run(*args, status=0, **options):
    p = subprocess.run(list(map(str, args)), cwd=ROOT, capture_output=True, timeout=60, **options)
    if status is not None and p.returncode != status:
        raise Failure(f'{" ".join(map(str, args))}: exit {p.returncode}\n' + (p.stdout + p.stderr).decode(errors='replace')[-3000:])
    return p


def wasmtime(module, *args, options=()):
    return run('wasmtime', 'run', '-W', 'memory64=y', *options, module, *args, status=None)


class Target:
    """One target: its compiled library and runtime, and how a program is built for it."""

    def __init__(self, name, compiler, work):
        self.name, self.compiler, self.work = name, compiler, work/name
        self.work.mkdir()
        self.libc = self.c(HERE/'libc.c', '_libc.o')
        self.runtime = self.scarp(ROOT/'runtime/scarp_rt.scarp', '_runtime.o')

    def c(self, source, out):
        run('clang', f'--target={self.name}', *CFLAGS, '-c', source, '-o', self.work/out)
        return self.work/out

    def scarp(self, source, out, *options):
        run(self.compiler, source, '--target', self.name, '-o', self.work/out, '--no-cache', *options)
        return self.work/out

    def link(self, out, *objects, options=()):
        run('clang', f'--target={self.name}', *LINK, *options, self.libc, self.runtime, *objects, '-o', self.work/out)
        return self.work/out


def fixture_source(target, path):
    """The fixtures are written for x86-64: a main of i64, which no C runtime calls, and u64 for size_t."""
    text = path.read_text().replace('F main() -> i64 export', 'F main() -> i32 export').replace('ret cvt(i64, result - 42)', 'ret cvt(i32, result - 42)')
    if target == 'wasm32':
        text = re.sub(r'^(F malloc\(\w+: )u64', r'\1usize', text, flags=re.M)
        text = text.replace('= alignof(Buffer)', '= cvt(u64, alignof(Buffer))')
    return text


def companion_source(target, path):
    text = path.read_text().replace('uint64_t address', 'uintptr_t address')
    if target == 'wasm32':
        # A type of 32 bits or fewer computes in 32 (operators.md): the count of a shift, and MIN / -1, which traps.
        text = re.sub(r'(unsigned\)\(\(u?int(?:8|16|32)_t\)b & )63', r'\g<1>31', text)
        text = text.replace('if (b != 0) { CHECK("div_i32"', 'if (b != 0 && !(a == INT32_MIN && b == -1)) { CHECK("div_i32"')
    return text


def fixtures(t):
    for path in sorted((ROOT/'tests/run').glob('*.scarp')):
        yield f'{t.name} fixture {path.stem}', lambda path=path: fixture(t, path)


def fixture(t, path):
    name = path.stem
    source = t.work/f'{name}.scarp'
    source.write_text(fixture_source(t.name, path))
    objects = []
    if path.with_suffix('.c').exists():
        companion = t.work/f'{name}.c'
        companion.write_text(companion_source(t.name, path.with_suffix('.c')))
        objects.append(t.c(companion, f'{name}.companion.o'))
    status = int(path.with_suffix('.exit').read_text()) if path.with_suffix('.exit').exists() else 0
    built = {'object': t.scarp(source, f'{name}.o'), 'assembly': assembled(t, source, name)}
    for how, module in built.items():
        p = wasmtime(t.link(f'{name}.{how}.wasm', module, *objects))
        want = path.with_suffix('.out').read_bytes()
        if t.name == 'wasm32' and name == 'ops':
            # MIN / -1 and MIN % -1 of i32 are not computed.
            want = want.replace(b'17200', b'17198')
        if p.returncode != status or p.stdout != want:
            raise Failure(f'from the {how}: exit {p.returncode}\n{p.stdout.decode(errors="replace")}{p.stderr.decode(errors="replace")}')


def code_text(obj):
    """The instructions of an object: of an operand the linker fills, only its kind and what is added to it."""
    lines = []
    for line in run('llvm-objdump', '-dr', '--no-show-raw-insn', '--no-leading-addr', obj).stdout.decode().splitlines()[3:]:
        relocation = re.search(r'(R_WASM_\w+)\s.*?([+-]\d+)?$', line)
        if relocation:
            lines[-1] = lines[-1].split()[0]
            lines.append(relocation[1] + (relocation[2] or ''))
        elif line.strip() and not line.startswith('<'):
            lines.append(' '.join(line.split('#')[0].split()))
    return lines


def assembled(t, source, name):
    """The object clang makes of the -S text; its code must be the compiler's own."""
    text = t.scarp(source, f'{name}.s', '-S')
    out = t.work/f'{name}.s.o'
    own = t.scarp(source, f'{name}.own.o')
    if t.name == 'wasm64' and 'call_indirect' in text.read_text():
        # LLVM's assembler knows only a table of 32-bit indices, and rejects clang's own -S of such a call too.
        return own
    run('clang', f'--target={t.name}', '-c', text, '-o', out)
    if code_text(out) != code_text(own):
        raise Failure('the assembly text and the object hold other instructions')
    return out


def abi(t):
    module = t.link('abi.wasm', t.scarp(HERE/'abi.scarp', 'abi.o'), t.c(HERE/'abi.c', 'abi.companion.o'))
    p = wasmtime(module)
    if p.returncode or not p.stdout.startswith(b'abi: '):
        raise Failure(f'exit {p.returncode}\n{p.stdout.decode()}{p.stderr.decode()}')
    text = t.link('abi.s.wasm', assembled(t, HERE/'abi.scarp', 'abi'), t.work/'abi.companion.o')
    if wasmtime(text).stdout != p.stdout:
        raise Failure('the program of the assembly text differs')


# Conversions with a float side, against exact arithmetic.

INTS = [(f'{"i" if signed else "u"}{bits}', bits, signed) for bits in (8, 16, 32, 64) for signed in (True, False)]
MODES = ('', 'rne', 'rtz', 'rdn', 'rup')
FORMATS = {'f32': (24, -149, 128, '<f', '<I'), 'f64': (53, -1074, 1024, '<d', '<Q')}


def rounded(x, mode):
    """The integer x (a Fraction) rounds to."""
    down = x.numerator // x.denominator
    if x == down or mode == 'rdn':
        return down
    if mode == 'rup':
        return down + 1
    if mode == 'rtz':
        return down if x > 0 else down + 1
    half = x - down
    if half == Fraction(1, 2):
        return down + down % 2
    return down + (half > Fraction(1, 2))


def nearest_float(x, kind, mode):
    """The bits of the float x (a Fraction that is not 0) rounds to."""
    precision, least, top, pack, word = FORMATS[kind]
    exponent = abs(x).numerator.bit_length() - abs(x).denominator.bit_length()
    if abs(x) < Fraction(2)**exponent:
        exponent -= 1
    unit = Fraction(2)**max(exponent - precision + 1, least)
    value = rounded(x/unit, mode)*unit
    largest = (Fraction(2)**precision - 1)*Fraction(2)**(top - precision)
    if abs(value) > largest:
        away = mode in ('', 'rne') or (mode == 'rup') == (x > 0) and mode != 'rtz'
        value = math.copysign(math.inf if away else float(largest), x)
    elif value == 0:
        value = math.copysign(0.0, x)
    return struct.unpack(word, struct.pack(pack, float(value)))[0]


def float_values(kind):
    precision, least, top, pack, word = FORMATS[kind]
    values = [0.0, 0.5, 0.99, 1.0, 1.5, 2.5, 127.5, 127.4, 128.5, 255.4, 255.5, 255.9, 32767.5, 65535.4, 65535.5, 2147483647.5,
              2147483646.5, 4294967295.5, 4294967294.5, 2.0**31, 2.0**32, 2.0**63, 2.0**64, 2.0**63*(1 - 2.0**-24),
              2.0**64*(1 - 2.0**-24), 2.0**63*(1 - 2.0**-53), 2.0**64*(1 - 2.0**-53), 2.0**-140, 1e30, math.inf]
    if kind == 'f64':
        values += [1 + 2.0**-24, 1 + 2.0**-24 + 2.0**-52, 1 + 3*2.0**-24, 1 + 2.0**-25, 1e-300, 2.0**-150, 3*2.0**-150, 2.0**-149*1.25,
                   2.0**128*(1 - 2.0**-25), 2.0**128*(1 - 2.0**-26), 2.0**128, 1e300, 0.1, 1/3, math.pi]
    values = {struct.unpack(pack, struct.pack(pack, v))[0] for v in values}
    return sorted(values) + sorted(-v for v in values) + [math.nan]


def int_values(bits, signed):
    low, high = (-2**(bits - 1), 2**(bits - 1) - 1) if signed else (0, 2**bits - 1)
    values = {0, 1, 3, low, low + 1, high, high - 1}
    for at in (24, 25, 53, 54, 60, 62, 63):
        for near in (-3, -1, 1, 2, 3):
            values |= {2**at + near, -(2**at + near), 2**63 + 2**(at - 1 if at > 1 else 0) + near, 3*2**(at - 1) + near}
    values |= {0x8000000000000400, 0x8000000000000401, 0x8000000000000c00, 0x8000008000000000, 0x8000008000000001, 0x7fffffbfffffffff,
               0x20000000000001, 0x1000001, 0x1000003, 0xffffffff7fffffff, 0xfffffffffffffbff, 0xfffffffffffffc00}
    return sorted(v for v in values if low <= v <= high)


def conversions(t):
    source, declared, tables, calls, traps = ['unit conversions'], [], [], [], []
    width = {'f32': 'uint32_t', 'f64': 'uint64_t'}
    kinds = [(n, n) for n, _, _ in INTS] + [('f32', 'f32'), ('f64', 'f64')]
    c_of = {name: ('' if signed else 'u') + f'int{bits}_t' for name, bits, signed in INTS} | {'f32': 'float', 'f64': 'double'}
    int_of = {name: (bits, signed) for name, bits, signed in INTS}
    for start, _ in kinds:
        for to, _ in kinds:
            if start == to or start in int_of and to in int_of:
                continue
            for mode in MODES:
                name = f'to_{to}_{start}_{mode or "current"}'
                source.append(f'F {name}(v: {start}) -> {to} export "{name}":\n\tret cvt({to}, v{", " + mode if mode else ""})')
                declared.append(f'{c_of[to]} {name}({c_of[start]});')
                good = []
                values = int_values(*int_of[start]) if start in int_of else float_values(start)
                for value in values:
                    if start in int_of:
                        given = f'({c_of[start]}){value % 2**64}u'
                    else:
                        pack, word = FORMATS[start][3:]
                        given = str(struct.unpack(word, struct.pack(pack, value))[0]) + 'u'
                    if to in int_of:
                        bits, signed = int_of[to]
                        low, high = (-2**(bits - 1), 2**(bits - 1) - 1) if signed else (0, 2**bits - 1)
                        whole = rounded(Fraction(value), mode) if math.isfinite(value) else None
                        if whole is None or not low <= whole <= high:
                            traps.append((name, start, given))
                            continue
                        good.append((given, f'({c_of[to]}){whole % 2**64}u'))
                    elif value == 0 or not math.isfinite(value):
                        if value != value:
                            continue
                        pack, word = FORMATS[to][3:]
                        good.append((given, str(struct.unpack(word, struct.pack(pack, float(value)))[0]) + 'u'))
                    else:
                        good.append((given, str(nearest_float(Fraction(value), to, mode)) + 'u'))
                bits_in = c_of[start] if start in int_of else width[start]
                bits_out = c_of[to] if to in int_of else width[to]
                tables.append(f'static const struct {{ {bits_in} in; {bits_out} out; }} t_{name}[] = {{ {", ".join(f"{{{a}, {b}}}" for a, b in good)} }};')
                calls.append(f'  for (unsigned i = 0; i < sizeof t_{name} / sizeof *t_{name}; i++) {{ {c_of[start]} in; memcpy(&in, &t_{name}[i].in, sizeof in);'
                             f' {c_of[to]} out = {name}(in); if (memcmp(&out, &t_{name}[i].out, sizeof out)) {{ printf("FAIL {name} case %u\\n", i); bad = 1; }} n++; }}')
    # One case of each kind of value for each function traps in a run of its own: a trap ends the instance.
    chosen = {}
    for name, start, given in traps:
        chosen.setdefault(name, []).append((start, given))
    cases = [(name, start, given) for name, all_ in chosen.items() for start, given in {all_[0], all_[len(all_)//2], all_[-1]}]
    text = ['#include <stdint.h>\n#include <stdio.h>\n#include <string.h>', *declared, *tables, 'static volatile int64_t sink;']
    text.append('__attribute__((export_name("trap_case"))) void trap_case(int k) { switch (k) {')
    for k, (name, start, given) in enumerate(cases):
        kind = c_of[start]
        text.append(f'  case {k}: {{ {width.get(start, kind)} bits = {given}; {kind} in; memcpy(&in, &bits, sizeof in); sink = (int64_t){name}(in); break; }}')
    text.append('} }\nint main(void) { int bad = 0, n = 0;')
    text += calls + ['  printf("%d\\n", n); return bad; }']
    (t.work/'conversions.scarp').write_text('\n\n'.join(source) + '\n')
    (t.work/'conversions.c').write_text('\n'.join(text) + '\n')
    module = t.link('conversions.wasm', t.scarp(t.work/'conversions.scarp', 'conversions.o'), t.c(t.work/'conversions.c', 'conversions.c.o'))
    p = wasmtime(module)
    if p.returncode or int(p.stdout) < 4000:
        raise Failure(p.stdout.decode()[:2000] + p.stderr.decode())
    ready = t.work/'conversions.cwasm'
    run('wasmtime', 'compile', '-W', 'memory64=y', module, '-o', ready)

    def trapped(k):
        p = wasmtime(ready, k, options=('--allow-precompiled', '--invoke', 'trap_case'))
        return p.returncode != 0 and b'wasm trap' in p.stderr
    with ThreadPoolExecutor(4) as pool:
        missed = [cases[k] for k, ok in enumerate(pool.map(trapped, range(len(cases)))) if not ok]
    if missed:
        raise Failure(f'no trap: {missed[:10]}')


def spec(t):
    for example in load_examples():
        if not example['fixture'] and example['metadata']['Expect'] in ('run', 'trap', 'reject', 'check'):
            yield f'{t.name} spec {example["id"]}', lambda example=example: spec_case(t, example)


def spec_case(t, example):
    name = example['id'].replace('/', '-')
    expected = example['metadata']['Expect']
    if (t.name, example['id']) in SPEC_SKIP or example['id'] in SPEC_SKIP:
        return 'skipped'
    checked = run(t.compiler, 'check', example['path'], '--target', t.name, '--diagnostic-format=plain', status=None)
    if (checked.returncode == 1) != (expected == 'reject'):
        raise Failure(f'check: exit {checked.returncode}\n{checked.stderr.decode()}')
    if expected in ('reject', 'check'):
        return None
    objects = [t.scarp(example['path'], f'{name}.o')]
    if companion_path(example):
        # A long has 64 bits where the examples were written.
        companion = t.work/f'{name}.c'
        companion.write_text(re.sub(r'\blong\b', 'long long', companion_path(example).read_text()))
        objects.append(t.c(companion, f'{name}.c.o'))
    p = wasmtime(t.link(f'{name}.wasm', *objects))
    trapped = p.returncode != 0 and b'wasm trap' in p.stderr
    if trapped != (expected == 'trap') or expected == 'run' and p.returncode != 0:
        raise Failure(f'expected {expected}: exit {p.returncode}\n{p.stderr.decode()}')
    return None


def programs(t):
    """Larger programs: the same output as the program compiled for this machine."""
    json, lox = ROOT/'examples/json', ROOT/'examples/clox/scarp'
    for name, entry, arguments in (
            ('json', json/'scarp/main.scarp', [[f'fixtures/{p.name}'] for p in sorted((json/'fixtures').iterdir())]),
            ('clox', lox/'main.scarp', [[f'fixtures/{p.name}'] for p in sorted((lox/'fixtures').iterdir())])):
        def case(name=name, entry=entry, arguments=arguments):
            folder = entry.parent if (entry.parent/'fixtures').is_dir() else entry.parent.parent
            native = t.work/f'{name}.native'
            run(t.compiler, entry, '-o', f'{native}.o', '--no-cache')
            run('cc', f'{native}.o', '-o', native)
            module = t.link(f'{name}.wasm', t.scarp(entry, f'{name}.o'))
            for argument in arguments:
                want = subprocess.run([native, *argument], cwd=folder, capture_output=True, timeout=30)
                got = wasmtime(module, *argument, options=('--dir', f'{folder}::/'))
                if (got.returncode, got.stdout) != (want.returncode, want.stdout):
                    raise Failure(f'{argument}: exit {got.returncode}, not {want.returncode}\n{got.stderr.decode()[-800:]}')
        yield f'{t.name} program {name}', case


def valid(t, entry):
    """The object of a program that is not run links into a module the engine accepts."""
    name = Path(entry).parent.name
    out = t.work/f'{name}.valid.wasm'
    run('wasm-ld', *(['-mwasm64'] if t.name == 'wasm64' else []), '--no-entry', '--export-all', '--allow-undefined',
        t.scarp(ROOT/entry, f'{name}.valid.o'), '-o', out)
    run('wasmtime', 'compile', '-O', 'opt-level=0', '-W', 'memory64=y', out, '-o', f'{out}.c')


def determinism(t):
    """The bytes do not depend on the threads or on the cache, and the cache keeps the targets apart."""
    entry = ROOT/'examples/clox/scarp/main.scarp'
    want = t.scarp(entry, 'one.o', '--jobs', '1').read_bytes()
    if t.scarp(entry, 'many.o', '--jobs', '16', '--schedule-seed', '7').read_bytes() != want:
        raise Failure('the output depends on the threads')
    cache = t.work/'cache'
    other = 'x86_64-linux'
    plain = {}
    run(t.compiler, entry, '-o', t.work/'x86.o', '--no-cache')
    plain[other] = (t.work/'x86.o').read_bytes()
    plain[t.name] = want
    for round_ in range(2):
        for target in (other, t.name):
            out = t.work/f'cached.{target}.o'
            run(t.compiler, entry, '--target', target, '-o', out, '--cache-dir', cache, *(['--verify-cache'] if round_ else []))
            if out.read_bytes() != plain[target]:
                raise Failure(f'{target}: the output from the cache differs')


def reviewed(t):
    """Found in a review: a loop of nothing after a branch, 32 bits that wrap before they are widened, and a narrow
    argument from C, whose upper bits mean nothing, to a function called by its address."""
    (t.work/'reviewed.scarp').write_text('''unit reviewed

F call_dirty(f: *fn(u8) -> i32, value: u32) -> i32 extern "call_dirty"

F halt(failed: bool):
	if failed:
		while true:
			continue
	ret

F low(x: u8) -> i32:
	if x > 255:
		ret 1
	ret cvt(i32, cvt(u32, x) / 2)

F wrap(x: u32) -> u64 export "wrap":
	let y: u32 = cvt(u32, x + 1)
	ret cvt(u64, y) + 1

F main() -> i32 export "main":
	halt(false)
	if wrap(4294967295) != 1:
		ret 2
	if call_dirty(&low, 511) != 127:
		ret 3
	ret 0
''')
    (t.work/'dirty.c').write_text('int call_dirty(int (*f)(int), unsigned v) { return f((int)v); }\n')
    module = t.link('reviewed.wasm', t.scarp(t.work/'reviewed.scarp', 'reviewed.o'), t.c(t.work/'dirty.c', 'dirty.o'))
    p = wasmtime(module)
    if p.returncode:
        raise Failure(f'exit {p.returncode} {p.stderr.decode()}')
    if t.name == 'wasm32':
        (t.work/'large.scarp').write_text('unit large\n\nE Large:\n\tNONE\n\tSOME([2147483645]u8)\n\nF size(p: *Large) -> usize export "size":\n\tret sizeof(Large)\n')
        p = run(t.compiler, 'check', t.work/'large.scarp', '--target', t.name, status=1)
        if b'exceeds usize' not in p.stderr:
            raise Failure(p.stderr.decode())


def rejected(t):
    source = t.work/'twice.scarp'
    source.write_text('unit twice\n\nF setjmp(buffer: *u8) -> i32 attr(returns_twice) extern "setjmp"\n\n'
                      'F main() -> i32 export "main":\n\tlet buffer = zero([512]u8)\n\tret setjmp(&buffer[0])\n')
    p = run(t.compiler, source, '--target', t.name, '-o', t.work/'twice.o', '--no-cache', '--diagnostic-format=plain', status=1)
    if b'returns twice' not in p.stderr:
        raise Failure(p.stderr.decode())
    run(t.compiler, source, '-o', t.work/'twice.o', '--no-cache')
    p = run(t.compiler, source, '--target', 'wasm', '-o', t.work/'none.o', '--no-cache', status=None)
    if p.returncode == 0 or b'wasm32' not in p.stderr:
        raise Failure('an unknown target: ' + p.stderr.decode())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--only', default='', help='run the cases whose name holds this text')
    args = parser.parse_args()
    missing = [tool for tool in ('clang', 'wasm-ld', 'wasmtime', 'llvm-objdump') if not shutil.which(tool)]
    if missing:
        print(f'wasm: NOT TESTED: {", ".join(missing)} not found')
        return 0
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='wasm-', dir=ROOT/'out') as td:
        cases = []
        for name in TARGETS:
            t = Target(name, args.compiler.resolve(), Path(td))
            cases += [(f'{name} conversions', lambda t=t: conversions(t)), (f'{name} abi', lambda t=t: abi(t)),
                      (f'{name} determinism', lambda t=t: determinism(t)), (f'{name} rejected', lambda t=t: rejected(t)),
                      (f'{name} reviewed', lambda t=t: reviewed(t)),
                      (f'{name} valid aobench', lambda t=t: valid(t, 'examples/aobench/main.scarp'))]
            cases += [*fixtures(t), *programs(t), *spec(t)]
        cases = [c for c in cases if args.only in c[0]]

        def outcome(case):
            try:
                return case[0], 'skipped' if case[1]() == 'skipped' else None, None
            except (Failure, OSError, ValueError, subprocess.TimeoutExpired) as error:
                return case[0], None, str(error) or repr(error)
        with ThreadPoolExecutor(min(8, os.cpu_count() or 1)) as pool:
            results = list(pool.map(outcome, cases))
    failed = [(name, error) for name, _, error in results if error]
    for name, error in failed:
        print(f'FAIL {name}: {error}')
    skipped = sum(1 for _, skip, _ in results if skip)
    print(f'wasm: {len(results) - len(failed) - skipped} of {len(results)} cases passed on {" and ".join(TARGETS)}'
          + (f', {skipped} skipped' if skipped else ''))
    return bool(failed)


if __name__ == '__main__':
    sys.exit(main())
