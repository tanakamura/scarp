#!/usr/bin/env python3
"""Machine instructions an F declares (insn, needs) and the intrinsics: docs/language_v2/machine.md."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import re
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP, run

FIXTURE = ROOT / 'tests/run/machine.scarp'

# A declaration, and the instruction objdump must read in a function that returns its result.
ENCODINGS = [
    ('F f(a: u64, b: u64) -> u64 insn "rvm: vex.lz.f2.0f38.w1 f5 /r"', 'pdep rax,rdi,rsi'),
    ('F f(a: u64, b: u64) -> u64 insn "RVM: VEX.LZ.F3.0F38.W1 F5 /r"', 'pext rax,rdi,rsi'),
    ('F f(a: u32, b: u32) -> u32 insn "rvm: vex.lz.0f38.w0 f2 /r"', 'andn eax,edi,esi'),
    ('F f(a: u64) -> u64 insn "vm: vex.lz.0f38.w1 f3 /3"', 'blsi rax,rdi'),
    ('F f(a: u64, b: u64) -> u64 insn "rmv: vex.lz.0f38.w1 f7 /r"', 'bextr rax,rdi,rsi'),
    ('F f(a: u64) -> u64 insn "rmi: vex.lz.f2.0f3a.w1 f0 /r ib"', 'rorx rax,rdi,0x7'),
    ('F f(a: u64) -> u64 insn "rm: F3 REX.W 0F B8 /r"', 'popcnt rax,rdi'),
    ('F f(a: u32) -> u32 insn "rm: F3 0F BD /r"', 'lzcnt eax,edi'),
    ('F f(a: u16) -> u16 insn "rm: 66 F3 0F B8 /r"', 'popcnt ax,di'),
    ('F f(a: u32, b: u8) -> u32 insn "rrm: F2 0F 38 F0 /r"', 'crc32 eax,sil'),
    ('F f(a: u64, b: u64) -> u64 insn "rrm: REX.W 0F AF /r"', 'imul rax,rsi'),
    ('F f(a: u64) -> u64 insn "rmi: REX.W 6B /r ib"', 'imul rax,rdi,0x7'),
    ('F f(a: u64) -> u64 insn "mmi: REX.W C1 /1 ib"', 'ror rax,0x7'),
    ('F f(a: u64, b: u8) -> u64 insn "m,m,rcx: REX.W D3 /0"', 'rol rax,cl'),
    ('F f(a: f64, b: f64) -> f64 insn "rrm: F2 0F 5D /r"', 'minsd xmm0,xmm1'),
    ('F f(a: f32, b: f32) -> f32 insn "rrm: F3 0F 5F /r"', 'maxss xmm0,xmm1'),
    ('F f(a: f64, b: f64) -> f64 insn "rvm: vex.lig.f2.0f.wig 5f /r"', 'vmaxsd xmm0,xmm0,xmm1'),
    ('F f(a: f64) -> f64 insn "rmi: 66 0F 3A 0B /r ib"', 'roundsd xmm0,xmm0,0x7'),
    ('F f(a: f64, b: f64) -> f64 insn "rrm: 66 0F EF /r"', 'pxor xmm0,xmm1'),
    ('F f(a: f64) -> i64 insn "rm: F2 REX.W 0F 2D /r"', 'cvtsd2si rax,xmm0'),
    ('F f(a: f64) -> u64 insn "mr: 66 REX.W 0F 7E /r"', 'movq rax,xmm0'),
    ('F f(p: *u32) -> u32 insn "r,mem: 0F 38 F0 /r"', 'movbe eax,DWORD PTR [rdi]'),
    ('F f(p: *u8) -> u64 insn "r,mem: 0F B6 /r"', 'movzx eax,BYTE PTR [rdi]'),
    ('F f(p: *u64, x: u64) -> u64 insn "r,mem,r: REX.W 87 /r"', 'xchg QWORD PTR [rdi],rax'),
    ('F f(p: *u64, x: u64) -> u64 insn "r,mem,r: F0 REX.W 0F C1 /r"', 'lock xadd QWORD PTR [rdi],rax'),
    ('F f(p: *u64, old: u64, new: u64) -> u64 insn "rax,mem,rax,r: F0 REX.W 0F B1 /r"', 'lock cmpxchg QWORD PTR [rdi],rdx'),
    ('F f() -> u32 insn "rax: 0F 31 ~rdx" attr(effect)', 'rdtsc'),
    ('F f(p: *u8) insn "mem: 0F 18 /1"', 'prefetcht0 BYTE PTR [rdi]'),
    ('F f() insn ": F3 90"', 'pause'),
    ('F f() insn ": 0F AE F0"', 'mfence'),
    ('F f(a: f64, b: f64) -> f64 insn "xmm0,xmm0,r: 66 0F 54 /r"', None),
]

# The declarations and the features of tests/insn/vectors.scarp for each number of 32-bit elements.
VECTORS = ROOT / 'tests/insn/vectors.scarp'
LANES = {
    4: ('sse4.1', '"rrm: 0F 5F /r"', '"rm: 0F 50 /r"'),
    8: ('x86-64-v3', '"rvm: vex.256.0f.wig 5f /r"', '"rm: vex.256.0f.wig 50 /r"'),
}

# A declaration, and what the compiler says of it.
WRONG = [
    ('F f(a: u64) -> u64 insn "popcnt"', 'the notation is operands'),
    ('F f(a: u64) -> u64 insn "rq: 0F B8 /r"', "no operand is called 'q'"),
    ('F f(a: u64) -> u64 insn "r,rsp: 0F B8 /r"', "no operand is called 'rsp'"),
    ('F f(a: u64) -> u64 insn "rm: 0F B8 /9"', 'none of /r and /0 to /7'),
    ('F f(a: u64) -> u64 insn "rm: 0F zz /r"', "'zz' is no part of an encoding"),
    ('F f(a: u64) -> u64 insn "rm: /r"', 'there is no opcode'),
    ('F f(a: u64) -> u64 insn "rm: vex.lz.w1 f5 /r"', 'opcode map'),
    ('F f(a: u64) -> u64 insn "rm: vex.lz.0f.w2 f5 /r"', "'w2' is no part of a VEX prefix"),
    ('F f(a: u64) -> u64 insn "rm: 0F B8"', 'goes with /r or a digit'),
    ('F f(a: u64) -> u64 insn "rm: 0F B8 /1"', 'none with a digit'),
    ('F f(a: u64) -> u64 insn "rvm: vex.lz.0f.w1 f5 /r"', '3 operands, the function 2'),
    ('F f(a: u64, b: u64) -> u64 insn "rvm: 0F B8 /r"', 'goes with a VEX prefix'),
    ('F f(a: u64, b: u64) -> u64 insn "rmm: 0F B8 /r"', 'have one place'),
    ('F f(a: u64) -> u64 insn "rm: 0F B8 /r ib"', 'goes with ib'),
    ('F f(a: u64) -> u64 insn "r,mem: 0F B8 /r"', 'pointer to the memory'),
    ('F f(a: f64) -> u64 insn "rax,rcx: 0F B8"', 'a float or a vector is in an xmm register'),
    ('F f(a: f64) -> u64 insn "mm: 0F B8 /0"', 'both in an xmm register or neither'),
    ('F f(a: []u8) -> u64 insn "rm: 0F B8 /r"', 'a bool, an integer, a float, a pointer or a vector'),
    ('F f(a: f32x4) -> f32x4 insn "rm: vex.256.0f.wig 5f /r"\nF g(a: f32x4, b: f32x4) -> f32x4 export "g":\n\tret a & b', 'there is no such operator of f32x4'),
    ('F g(p: *const u8) export "g":\n\tmmio_write(p, 1)\n\tret', 'pointer to const'),
    ('F g(p: *u8) export "g":\n\tmmio_write(p)\n\tret', 'takes a pointer and the value'),
    ('F g(p: *[4]u8) export "g":\n\tmmio_read(p)\n\tret', 'of a number or a pointer'),
    ('F g(n: u32) -> u32 export "g":\n\tret mmio_read(n)', 'mismatch'),
    ('F g(n: u32) -> *u8 export "g":\n\tret ptrcast(*u8, n)', 'mismatch'),
    ('F g() -> *u8 export "g":\n\tret ptrcast(*u8, 0 - 1)', 'an address is a usize'),
    ('F g(n: *u8) -> *fn() export "g":\n\tret ptrcast(*fn(), n)', 'converts no function pointer'),
    ('F g(a: u32x4, b: u32x4) -> u32x4 export "g":\n\tret a * b', 'needs sse4.1'),
    ('F g(a: u8x16) -> u8x16 export "g":\n\tret a << 1', 'no instruction for this shift of u8x16'),
    ('F g(a: u32x4) -> u32x4 export "g":\n\tret a << 32', 'a constant less than the bits'),
    ('F g(a: u32x4, n: u32) -> u32x4 export "g":\n\tret a << n', 'a constant less than the bits'),
    ('F g(a: u32x4, b: i32x4) -> u32x4 export "g":\n\tret a + b', 'mismatch'),
    ('F g(a: u32x4) -> bool export "g":\n\tret a == a', 'there is no such operator'),
    ('F g(a: *f32x8) -> f32 export "g":\n\tret 1.0', 'needs avx2'),
    ('F f(a: u64) -> f32x4 insn "rm: 0F 5F /r"\nF h(a: u64) -> u64x4 insn "rm: 0F 5F /r"', 'needs avx2'),
    ('F f(a: u32) -> u64x2 intrinsic "splat"', 'intrinsic splat is F name'),
    ('F f(a: u32) -> u64 intrinsic "bits"', 'intrinsic bits is F name'),
    ('F f(a: u64) -> u64 intrinsic "popcnt"', 'no intrinsic is called popcnt'),
    ('F f(a: u64) -> u64 intrinsic "popcount"', 'intrinsic popcount is F name'),
    ('F f(a: u64) -> u64 extern "f" attr(effect)', None),
    ('F f(a: u64) -> u64 attr(effect):\n\tret a', 'effect is valid only on an F with insn'),
    ('F f(a: u64) -> u64 attr(inline) insn "rm: 0F B8 /r"', 'inline is valid only on an F with a body'),
]


def diagnostics(result):
    text = result.stderr.decode()
    return ' '.join(d['message'] for d in json.loads(text)['diagnostics']) if text.startswith('{') else text


def compile_text(compiler, path, text, *options):
    path.write_text(text)
    return subprocess.run([compiler, path, '-o', path.with_suffix('.o'), '--no-cache', *options], capture_output=True, timeout=60)


def encoding(compiler, work, index, declaration, want):
    # attr stands before insn.
    if declaration.endswith(' attr(effect)'):
        declaration = re.sub(r' insn (".*") attr\(effect\)', r' attr(effect) insn \1', declaration)
    head = re.match(r'F f\((.*?)\)(?: -> (\w+))?', declaration)
    names = [p.split(':')[0] for p in head[1].split(', ') if p]
    parameters, extra = head[1], ''
    if re.search(r'insn "\w*i:', declaration):
        # The immediate is a parameter of the instruction and not of its caller.
        declaration = declaration.replace(head[1], head[1] + ', n: u8', 1)
        extra = ', 7'
    call = f'f({", ".join(names)}{extra})'
    body = f'\tret {call}\n' if head[2] else f'\t{call}\n\tret\n'
    result = f' -> {head[2]}' if head[2] else ''
    path = work / f'encoding{index}.scarp'
    made = compile_text(compiler, path, f'unit e\n{declaration}\nF caller({parameters}){result} export "caller":\n{body}')
    if want is None:
        assert made.returncode != 0, declaration
        return
    assert made.returncode == 0, (declaration, diagnostics(made))
    listing = run('objdump', '-d', '-M', 'intel', '--no-show-raw-insn', path.with_suffix('.o')).stdout.decode()
    found = [re.sub(r'\s+', ' ', line.split('\t', 1)[1]).strip() for line in listing.split('\n') if '\t' in line]
    assert want in found, (declaration, want, found)


def wrong(compiler, work, index, declaration, want):
    made = compile_text(compiler, work / f'wrong{index}.scarp', f'unit e\n{declaration}\n')
    assert made.returncode == 1, (declaration, made.returncode)
    assert want is None or want in diagnostics(made), (declaration, want, diagnostics(made))


def uses(compiler, work):
    """What a use of the F may not do, and what the target must have."""
    head = 'unit e\nF f(a: u64) -> u64 insn "rm: F3 REX.W 0F B8 /r" needs "popcnt"\n'
    shift = 'F s(a: u64, n: u8) -> u64 insn "mmi: REX.W C1 /1 ib"\n'
    call = head + 'F g(a: u64) -> u64 export "g":\n\tret f(a)\n'
    path = work / 'uses.scarp'
    # A declaration that nothing calls needs nothing.
    assert compile_text(compiler, path, head).returncode == 0
    assert 'f needs popcnt' in diagnostics(compile_text(compiler, path, call))
    assert compile_text(compiler, path, call, '--features', 'sse3, POPCNT').returncode == 0
    assert compile_text(compiler, path, call, '--features=x86-64-v2').returncode == 0
    assert 'f is an x86-64 instruction' in diagnostics(compile_text(compiler, path, call, '--target', 'wasm32', '--features', 'popcnt'))
    address = head + 'F g() -> bool export "g":\n\tlet p: ^fn(u64) -> u64 = &f\n\tret p == &f\n'
    assert compile_text(compiler, path, address, '--features', 'popcnt').returncode != 0
    assert 'a byte of the instruction' in diagnostics(compile_text(compiler, path, head + shift + 'F g(a: u64, n: u8) -> u64 export "g":\n\tret s(a, n)\n'))
    # An instruction that only gives its result is made once for two uses, and not at all for none; one with an effect
    # is made each time.
    for attributes, count in (('', 1), (' attr(effect)', 3)):
        text = f'unit e\nF f(a: u64) -> u64{attributes} insn "rm: F3 REX.W 0F B8 /r"\nF g(a: u64) -> u64 export "g":\n\tlet unused = f(a + 1)\n\tret f(a) ^ (f(a) << 3)\n'
        made = compile_text(compiler, path, text)
        assert made.returncode == 0, diagnostics(made)
        listing = run('objdump', '-d', path.with_suffix('.o')).stdout.decode()
        assert listing.count('popcnt') == count, listing


def cached(compiler, work):
    """The compile cache tells the features apart, and the text of the notation."""
    path, cache = work / 'cached.scarp', work / 'cache'
    text = 'unit e\nF f(a: u64) -> u64 insn "rm: F3 REX.W 0F B8 /r" needs "popcnt":\n\tret a\nF g(a: u64) -> u64 export "g":\n\tret f(a)\n'
    outputs = []
    for source, features in ((text, 'none'), (text, 'popcnt'), (text, 'none'), (text.replace('B8', 'BD'), 'popcnt')):
        path.write_text(source)
        run(compiler, path, '-o', path.with_suffix('.o'), '--cache-dir', cache, '--features', features)
        outputs.append(path.with_suffix('.o').read_bytes())
    assert outputs[0] == outputs[2] and len(set(outputs)) == 3


def fixture(compiler, work, name, *options):
    program = work / name
    run(compiler, FIXTURE, '-o', program.with_suffix('.o'), '--no-cache', *options)
    if '--target' in options:
        # Compiled: tests/wasm.py runs the programs of tests/run.
        return
    run('cc', program.with_suffix('.o'), '-o', program)
    assert run(program).stdout == FIXTURE.with_suffix('.out').read_bytes(), name


def vectors(compiler, work, lanes):
    features, largest, signs = LANES[lanes]
    text = VECTORS.read_text().replace('LANES', str(lanes)).replace('insn MAX', f'insn {largest}').replace('insn SIGNS', f'insn {signs}')
    path = work / f'vectors{lanes}.scarp'
    for options in ((), ('--verify-debug',)):
        made = compile_text(compiler, path, text, '--features', features, *options)
        assert made.returncode == 0, diagnostics(made)
    run('cc', path.with_suffix('.o'), '-o', path.with_suffix(''))
    assert run(path.with_suffix('')).stdout == VECTORS.with_suffix(f'.{lanes}.out').read_bytes(), lanes
    # -S gives the same code by as.
    run(compiler, path, '-S', '-o', path.with_suffix('.s'), '--no-cache', '--features', features)
    run('as', path.with_suffix('.s'), '-o', path.with_suffix('.as.o'))
    code = [run('objdump', '-d', '--no-show-raw-insn', path.with_suffix(suffix)).stdout.split(b'\n', 3)[3] for suffix in ('.o', '.as.o')]
    assert re.sub(rb'<.*?>', b'', code[0]) == re.sub(rb'<.*?>', b'', code[1]), lanes
    listing = run('objdump', '-d', path.with_suffix('.o')).stdout.decode()
    # A function with vectors of 32 bytes has no instruction on them without a VEX prefix.
    assert lanes == 4 or not re.search(r'\t(movups|addss|movq|mulps|xorps) .*%xmm', listing.split('<root::many>:')[1].split('\n\n')[0])
    assert compile_text(compiler, path, text, '--target', 'wasm32').returncode != 0


def operator_functions(size):
    """An F for each operator and the splat of each type of vectors of size bytes, and the instruction it is made of."""
    made = []
    for at, bits in enumerate((8, 16, 32, 64)):
        letter = 'bwdq'[at]
        for sign in 'ui':
            kind = f'{sign}{bits}'
            operators = {'+': f'padd{letter}', '-': f'psub{letter}', '&': 'pand', '|': 'por', '^': 'pxor'}
            if bits in (16, 32):
                operators['*'] = f'pmull{letter}'
            if bits > 8:
                operators['<< 3'] = f'psll{letter}'
                if sign == 'u' or bits < 64:
                    operators['>> 3'] = f'ps{"r" + ("l" if sign == "u" else "a")}{letter}'
            made += [(kind, operator, name) for operator, name in operators.items()]
            made.append((kind, 'splat', f'broadcast{letter}'))
    for kind, letter in (('f32', 's'), ('f64', 'd')):
        made += [(kind, operator, name + 'p' + letter) for operator, name in {'+': 'add', '-': 'sub', '*': 'mul', '/': 'div'}.items()]
        made.append((kind, 'splat', f'broadcast{"d" if letter == "s" else "q"}'))
    return [(kind, f'{kind}x{size * 8 // int(kind[1:])}', operator, name) for kind, operator, name in made]


def operators(compiler, work, size, features):
    """Each operator of vectors is the instruction of its name: what the compiler calls it, in -S, is what objdump reads."""
    functions, text = operator_functions(size), 'unit e\n'
    for i, (kind, vector, operator, _) in enumerate(functions):
        if operator == 'splat':
            text += f'F s{i}(x: {kind}) -> {vector} intrinsic "splat"\nF f{i}(p: *{vector}, x: {kind}) export "f{i}":\n\t*p = s{i}(x)\n\tret\n'
        else:
            right = operator if ' ' in operator else operator + ' b'
            text += f'F f{i}(p: *{vector}, a: {vector}, b: {vector}) export "f{i}":\n\t*p = a {right}\n\tret\n'
    path = work / f'operators{size}.{features}.scarp'
    made = compile_text(compiler, path, text, '--features', features)
    assert made.returncode == 0, diagnostics(made)
    run(compiler, path, '-S', '-o', path.with_suffix('.s'), '--no-cache', '--features', features)
    called = re.findall(r'# insn (\w+)$', path.with_suffix('.s').read_text(), re.M)
    listing = run('objdump', '-d', '--no-show-raw-insn', path.with_suffix('.o')).stdout.decode()
    bodies = dict(re.findall(r'<(?:\w+::)?f(\d+)>:\n((?:.+\n)+)', listing))
    # The splat of 16 bytes without avx2 is made of shuffles.
    shuffles = {'b': ['punpcklbw', 'pshuflw', 'pshufd'], 'w': ['pshuflw', 'pshufd'], 'd': ['pshufd'], 'q': ['pshufd']}
    want, found = [], []
    for i, (_, _, operator, name) in enumerate(functions):
        names = ['v' + name if size == 32 else name]
        if operator == 'splat':
            names = ['vp' + name] if size == 32 else shuffles[name[-1]]
        want += names
        words = re.findall(r'\t(\w+)', bodies[str(i)])
        found += [word for word in words if word in names]
        assert all(word in words for word in names), (operator, names, bodies[str(i)])
    assert called == want == found, (size, [pair for pair in zip(called, want, found) if len(set(pair)) != 1])


def mmio(compiler, work):
    """Each access is done by one instruction of its width, as often as it is reached, in order."""
    head = 'unit e\nR U:\n\tdata: u32\n\tstatus: u32\n\tbyte: u8\n'
    text = head + """F f(u: *U, p: *u32) -> u32 export "f":
	while mmio_read(&u.status) & 1 == 0:
		mmio_write(&u.data, 0)
	let a = mmio_read(&u.status)
	let b = mmio_read(&u.status)
	p[0] = 3
	mmio_write(&u.data, 1)
	mmio_write(&u.data, 1)
	p[0] = 4
	mmio_read(&u.data)
	mmio_write(&u.byte, mmio_read(&u.byte))
	ret cvt(u32, a + b)
"""
    path = work / 'mmio.scarp'
    made = compile_text(compiler, path, text)
    assert made.returncode == 0, diagnostics(made)
    code = run('objdump', '-d', '-M', 'intel', '--no-show-raw-insn', path.with_suffix('.o')).stdout.decode()
    accesses = re.findall(r'(?:(BYTE|DWORD) PTR \[(rdi|rsi)(\+0x\w+)?\](,)?)', code)
    seen = [('w' if comma else 'r') + size[0] + register[1] + offset for size, register, offset, comma in accesses]
    # The loop's test stands before the loop and at its end: each turn still reads once.
    assert seen == ['rDd+0x4', 'wDd', 'rDd+0x4', 'rDd+0x4', 'rDd+0x4', 'wDs', 'wDd', 'wDd', 'wDs', 'rDd', 'rBd+0x8', 'wBd+0x8'], seen
    # The names are the program's when it declares them, also after a build that took them for the language's own.
    cache = ['--cache-dir', str(work / 'mmio-cache')]
    use = 'F g(p: *u32) -> u32 export "g":\n\tret mmio_read(p)\n'
    own = 'F mmio_read(p: *u32) -> u32:\n\tret cvt(u32, *p + 1)\n'
    path = work / 'mmio_own.scarp'
    objects = []
    for source in (use, own + use, use):
        path.write_text('unit e\n' + source)
        for options in (cache, ['--no-cache']):
            run(compiler, path, '-o', path.with_suffix('.o'), *options)
            objects.append(path.with_suffix('.o').read_bytes())
    assert objects[0] == objects[1] == objects[4] == objects[5] and objects[2] == objects[3] != objects[0]


def fixed_address(compiler, work):
    path = work / 'fixed_address.scarp'
    made = compile_text(compiler, path, (ROOT / 'tests/insn/fixed_address.scarp').read_text(), '--verify-debug')
    assert made.returncode == 0, diagnostics(made)
    run('cc', path.with_suffix('.o'), '-o', path.with_suffix(''))
    assert run(path.with_suffix('')).stdout == b'0 6 6\n'


def vector_abi(compiler, work):
    made = compile_text(compiler, work / 'vector_abi.scarp', (ROOT / 'tests/insn/vector_abi.scarp').read_text(), '--features', 'avx2')
    assert made.returncode == 0, diagnostics(made)
    run('cc', '-O1', '-mavx2', ROOT / 'tests/insn/vector_abi.c', work / 'vector_abi.o', '-o', work / 'vector_abi')
    assert run(work / 'vector_abi').stdout == b'ff\n'


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    flags = set(Path('/proc/cpuinfo').read_text().split())
    with tempfile.TemporaryDirectory(dir=ROOT / 'out') as name, ThreadPoolExecutor(8) as pool:
        work = Path(name)
        jobs = [pool.submit(fixture, compiler, work, 'base')]
        if {'popcnt', 'bmi1', 'bmi2', 'fma', 'abm', 'avx2'} <= flags:
            jobs.append(pool.submit(fixture, compiler, work, 'v3', '--features', 'x86-64-v3'))
            jobs.append(pool.submit(fixture, compiler, work, 'debug', '--features', 'x86-64-v3', '--verify-debug'))
        jobs += [pool.submit(fixture, compiler, work, target, '--target', target) for target in ('wasm32', 'wasm64')]
        if {'avx2', 'sse4_1'} <= flags:
            jobs += [pool.submit(vectors, compiler, work, lanes) for lanes in LANES] + [pool.submit(vector_abi, compiler, work)]
        jobs += [pool.submit(operators, compiler, work, 16, 'sse4.1'), pool.submit(operators, compiler, work, 32, 'x86-64-v3')]
        jobs.append(pool.submit(mmio, compiler, work))
        jobs.append(pool.submit(fixed_address, compiler, work))
        jobs += [pool.submit(encoding, compiler, work, i, *case) for i, case in enumerate(ENCODINGS)]
        jobs += [pool.submit(wrong, compiler, work, i, *case) for i, case in enumerate(WRONG)]
        jobs += [pool.submit(uses, compiler, work), pool.submit(cached, compiler, work)]
        failed = [job.exception() for job in jobs if job.exception()]
    assert not failed, '\n'.join(map(str, failed))
    print(f'machine instructions: {len(ENCODINGS)} encodings, {len(WRONG)} wrong notations, the fixture on each target, vectors of 16 and 32 bytes, each operator of them PASS')


if __name__ == '__main__':
    main()
