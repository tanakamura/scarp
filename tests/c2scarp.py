#!/usr/bin/env python3
"""c2scarp generation, layout rejection, C ABI and glibc integration tests."""
import argparse
from pathlib import Path
import tempfile

from support import ROOT, BOOTSTRAP, run

TOOL = ROOT / 'tools/c2scarp/c2scarp'
HEADER = r'''
#ifndef FIXTURE_H
#define FIXTURE_H
#include <stddef.h>
typedef unsigned long count_t;
enum Code { CODE_ZERO, CODE_LARGE = 0xffffffffU };
struct Pair { double x; count_t n; };
struct Big { double x; double y; double z; };
struct Node { struct Node *next; int value; };
struct Pointers { const int *read; int *const fixed; const int **nested; };
struct Arrays { int values[3]; double matrix[2][2]; enum Code code; };
struct __attribute__((aligned(32))) Aligned { unsigned char value; };
typedef struct { short value; } Anonymous;
typedef struct Pair PairAlias;
struct Clash { struct Pair *Pair; };
typedef int (*Callback)(int);
typedef void (*End)(void) __attribute__((noreturn));
struct Hooks { Callback callback; End end; };
struct Inner { int value; };
struct Outer { struct Inner inner; struct { int value; } named; };
struct RecursiveHooks { struct RecursiveHooks (*next)(struct RecursiveHooks); };
union Number { double real; long integer; unsigned char bytes[8]; };
struct Tagged { int tag; union { int integer; float real; } value; };
typedef union { struct Pair pair; double lanes[2]; } Overlay;
union Number number(union Number value);
struct Tagged tagged(struct Tagged value);
Overlay overlay(Overlay value);
int sum(int count, ...);
struct Pair pair(struct Pair value);
struct Big big(struct Big value);
int callback(Callback fn, int value);
int array_arg(const int values[3]);
void array_const(int values[const static 3]);
void function_arg(int fn(int));
int renamed(int value) __asm__("actual_renamed");
void no_return(void) __attribute__((noreturn));
_Noreturn void c11_no_return(void);
int twice(void) __attribute__((returns_twice));
End get_end(void);
void take_end(End fn);
void scalar(_Bool b, char c, unsigned char u, short s, unsigned short us,
            int i, unsigned int ui, long l, unsigned long ul,
            long long ll, unsigned long long ull, float f, double d);
struct Pair *get_pair(void);
struct Hidden;
struct Hidden *hidden(void);
#endif
'''

C_SOURCE = r'''
#include "fixture.h"
#include <stddef.h>
struct Pair pair(struct Pair p) { p.x += 1.5; p.n += 7; return p; }
struct Big big(struct Big p) { p.x += 1; p.y += 2; p.z += 3; return p; }
int callback(Callback fn, int value) { return fn(value); }
int array_arg(const int values[3]) { return values[0] + values[1] + values[2]; }
int actual_renamed(int value) { return value + 9; }
union Number number(union Number n) { n.integer += 1; return n; }
struct Tagged tagged(struct Tagged t) { t.value.real *= 2; return t; }
Overlay overlay(Overlay o) { o.lanes[0] += 1; o.pair.n += 2; return o; }
#include <stdarg.h>
int sum(int count, ...) { va_list a; va_start(a, count); int s = 0; while (count--) s += va_arg(a, int); va_end(a); return s; }
extern unsigned long sc_number_size(void), sc_tagged_size(void), sc_overlay_size(void), sc_overlay_align(void);
extern unsigned long sc_pair_size(void), sc_pair_align(void);
extern unsigned long sc_arrays_size(void), sc_arrays_align(void);
extern unsigned long sc_aligned_size(void), sc_aligned_align(void);
extern unsigned long sc_pair_offset(struct Pair *);
extern unsigned long sc_array_offset(struct Arrays *);
extern int sc_run(void);
int main(void) {
    struct Pair p = {0}; struct Arrays a = {0};
    if (sc_pair_size() != sizeof p || sc_pair_align() != _Alignof(struct Pair)) return 11;
    if (sc_arrays_size() != sizeof a || sc_arrays_align() != _Alignof(struct Arrays)) return 12;
    if (sc_aligned_size() != sizeof(struct Aligned) || sc_aligned_align() != _Alignof(struct Aligned)) return 13;
    if (sc_number_size() != sizeof(union Number) || sc_tagged_size() != sizeof(struct Tagged)) return 16;
    if (sc_overlay_size() != sizeof(Overlay) || sc_overlay_align() != _Alignof(Overlay)) return 17;
    sc_pair_offset(&p); sc_array_offset(&a);
    if (*(count_t *)((char *)&p + offsetof(struct Pair, n)) != 123) return 14;
    if (*(int *)((char *)&a + offsetof(struct Arrays, values) + 2 * sizeof(int)) != 99) return 15;
    return sc_run();
}
'''

SCARP_SOURCE = '''unit main
mod bindings
use bindings::Pair
use bindings::Big
use bindings::Arrays
use bindings::Aligned
use bindings::Number
use bindings::Tagged
use bindings::Overlay

F pair_size() -> usize export "sc_pair_size":
	ret sizeof(Pair)
F pair_align() -> usize export "sc_pair_align":
	ret alignof(Pair)
F arrays_size() -> usize export "sc_arrays_size":
	ret sizeof(Arrays)
F arrays_align() -> usize export "sc_arrays_align":
	ret alignof(Arrays)
F aligned_size() -> usize export "sc_aligned_size":
	ret sizeof(Aligned)
F aligned_align() -> usize export "sc_aligned_align":
	ret alignof(Aligned)
F number_size() -> usize export "sc_number_size":
	ret sizeof(Number)
F tagged_size() -> usize export "sc_tagged_size":
	ret sizeof(Tagged)
F overlay_size() -> usize export "sc_overlay_size":
	ret sizeof(Overlay)
F overlay_align() -> usize export "sc_overlay_align":
	ret alignof(Overlay)
F pair_offset(p: *Pair) -> usize export "sc_pair_offset":
	p.n = 123
	ret 0
F array_offset(p: *Arrays) -> usize export "sc_array_offset":
	p.values[2] = 99
	ret 0
F increment(n: i32) -> i32:
	ret cvt(i32, n + 5)
F run() -> i32 export "sc_run":
	let p = bindings::pair(Pair{x: 2.5, n: 10})
	if p.x != 4.0:
		ret 21
	if p.n != 17:
		ret 22
	let b = bindings::big(Big{x: 1.0, y: 2.0, z: 3.0})
	if b.x != 2.0 || b.y != 4.0 || b.z != 6.0:
		ret 23
	if bindings::callback(&increment, 3) != 8:
		ret 26
	if bindings::renamed(1) != 10:
		ret 27
	let values = zero([3]i32)
	values[0] = 1
	values[1] = 2
	values[2] = 3
	if bindings::array_arg(&values[0]) != 6:
		ret 28
	let n = bindings::number(Number{real: 1.0})
	if n.integer != 0x3ff0000000000001 || n.bytes[0] != 1:
		ret 29
	let t = bindings::tagged(Tagged{tag: 7, value: bindings::anonymous_record_2{real: 1.5}})
	if t.tag != 7 || t.value.real != 3.0:
		ret 30
	let o = bindings::overlay(Overlay{pair: Pair{x: 1.0, n: 5}})
	if o.lanes[0] != 2.0 || o.pair.n != 7:
		ret 31
	if bindings::sum(3, 1, 2, 3) != 6:
		ret 32
	ret 0
'''

GLIBC_SOURCE = '''unit main
mod libc

F run() -> i32 export "sc_run":
	let info = zero(libc::Stat)
	let path = ptrcast(*const i8, "/dev/null\\0".data)
	if libc::stat(path, &info) != 0:
		ret 31
	if info.st_mode & 0xf000 != 0x2000:
		ret 32
	let time = zero(libc::Timespec)
	if libc::clock_gettime(1, &time) != 0:
		ret 33
	if time.tv_sec < 0 || time.tv_nsec < 0 || time.tv_nsec >= 1000000000:
		ret 34
	let file = libc::fopen(path, ptrcast(*const i8, "r\\0".data))
	if file == null:
		ret 37
	if libc::fclose(file) != 0:
		ret 38
	ret 0
F stat_size() -> usize export "sc_stat_size":
	ret sizeof(libc::Stat)
F stat_align() -> usize export "sc_stat_align":
	ret alignof(libc::Stat)
F time_size() -> usize export "sc_time_size":
	ret sizeof(libc::Timespec)
F time_align() -> usize export "sc_time_align":
	ret alignof(libc::Timespec)
'''
GLIBC_C = '''#include <sys/stat.h>
#include <time.h>
extern int sc_run(void);
extern unsigned long sc_stat_size(void), sc_stat_align(void), sc_time_size(void), sc_time_align(void);
int main(void) {
 if (sc_stat_size() != sizeof(struct stat) || sc_stat_align() != _Alignof(struct stat)) return 41;
 if (sc_time_size() != sizeof(struct timespec) || sc_time_align() != _Alignof(struct timespec)) return 42;
 return sc_run();
}
'''


def config(work, *, structs=None, functions=None, args=None, header='fixture.h', module='bindings'):
    import json
    lines = [f'module = "{module}"', f'headers = [{json.dumps(header)}]',
             f'clang_args = {json.dumps(args or [])}', '[structs]']
    lines += [f'{name} = {json.dumps(c_name)}' for name, c_name in (structs or {}).items()]
    lines += ['[functions]']
    lines += [f'{name} = {json.dumps(c_name)}' for name, c_name in (functions or {}).items()]
    path = work / 'bindings.toml'
    path.write_text('\n'.join(lines) + '\n')
    return path


def generate(path, *, output=None, success=True):
    args = [TOOL, path]
    if output:
        args += ['-o', output]
    return run(*args, success=success)


def compile_run(compiler, work, scarp, c_source):
    source, c_file, obj, executable = (work / n for n in ('main.scarp', 'main.c', 'main.o', 'program'))
    source.write_text(scarp)
    c_file.write_text(c_source)
    run(compiler, 'check', source)
    run(compiler, source, '-o', obj, '--no-cache')
    run('clang', '-std=c11', '-D_GNU_SOURCE', '-no-pie', c_file, obj, '-o', executable)
    run(executable)


def positive(compiler, work):
    (work / 'fixture.h').write_text(HEADER)
    structs = {n: 'struct ' + n for n in
               ('Pair', 'Big', 'Node', 'Pointers', 'Arrays', 'Aligned', 'Clash', 'Hooks', 'Outer', 'Tagged')}
    structs.update({'Anon': 'Anonymous', 'PairAlias': 'PairAlias', 'Number': 'union Number',
                    'Overlay': 'Overlay'})
    names = ('pair', 'big', 'callback', 'array_arg', 'renamed', 'no_return',
             'c11_no_return', 'twice', 'get_end', 'take_end', 'scalar', 'hidden',
             'array_const', 'function_arg', 'number', 'tagged', 'overlay', 'sum')
    path = config(work, structs=structs, functions={n: n for n in names})
    (work / 'bindings').mkdir()
    output = work / 'bindings/lib.scarp'
    generate(path, output=output)
    result = output.read_text()
    assert generate(path).stdout.decode() == result
    assert 'pub T PairAlias = Pair' in result
    assert 'pub R Hidden\n' in result
    assert 'pub R Inner:' in result
    assert 'pub R Anon:' in result
    assert 'pub U Number:' in result and 'pub U Overlay:' in result
    assert 'pub U anonymous_record_2:\n\tinteger: i32\n\treal: f32' in result
    assert 'pub F array_const(values: *i32)' in result
    assert 'pub F function_arg(fn: *fn(i32) -> i32)' in result
    assert 'pub R Aligned attr(align(32)):' in result
    assert 'pub F twice() -> i32 attr(returns_twice)' in result
    assert 'pub F no_return() attr(noreturn)' in result
    assert 'pub F c11_no_return() attr(noreturn)' in result
    assert 'pub F get_end() -> *fn() attr(noreturn)' in result
    assert 'pub F take_end(fn: *fn() attr(noreturn))' in result
    assert 'pub F sum(count: i32, ...) -> i32 extern "sum"' in result
    assert 'extern "actual_renamed"' in result
    assert 'values: *const i32) -> i32 extern "array_arg"' in result
    assert 'nested: **const i32' in result
    assert 'fixed: const *i32' in result
    compile_run(compiler, work, SCARP_SOURCE, C_SOURCE)
    # SPEC-types-records permits this pointer-mediated recursion. The current
    # compiler rejects it, so verify generation separately from compiler support.
    path = config(work, structs={'RecursiveHooks': 'struct RecursiveHooks'})
    recursive = generate(path).stdout.decode()
    assert 'next: *fn(RecursiveHooks) -> RecursiveHooks' in recursive
    assert '# RecursiveHooks: C struct, size=8, align=8' in recursive
    # The same C struct becomes opaque if it is only used through a pointer.
    path = config(work, functions={'get_pair': 'get_pair'})
    opaque = generate(path).stdout.decode()
    assert 'pub R Pair\n' in opaque and '# Pair: C struct' not in opaque
    # Keyword field names are renamed deterministically, without altering layout.
    (work / 'keywords.h').write_text('struct Keywords { int true; int c_true; };')
    path = config(work, structs={'Keywords': 'struct Keywords'}, header='keywords.h')
    keywords = generate(path).stdout.decode()
    assert 'c_true: i32' in keywords and 'c_c_true: i32' in keywords
    # Parse options and local header paths resolve relative to TOML, not caller cwd.
    (work / 'inc').mkdir()
    (work / 'inc/local.h').write_text('#ifndef ENABLE\n#error missing define\n#endif\nstruct Local { unsigned long n; };')
    path = config(work, structs={'Local': 'struct Local'}, header='local.h', args=['-I', 'inc', '-DENABLE'])
    assert 'n: u64' in generate(path).stdout.decode()
    # Unsupported internals do not leak through an opaque struct, and unrelated
    # declarations are not translated.
    (work / 'hidden.h').write_text('struct Private { union { int x; double y; } u; }; '
                                  'struct Private *get_private(void); '
                                  'int no_prototype();')
    path = config(work, header='hidden.h', functions={'get_private': 'get_private'})
    assert 'pub R Private\n' in generate(path).stdout.decode()
    # Signedness and enum widths follow compiler flags, never typedef spelling.
    path = config(work, functions={'scalar': 'scalar'}, args=['-funsigned-char'])
    assert 'c: u8' in generate(path).stdout.decode()
    (work / 'enum.h').write_text('enum Small { X, Y }; struct Enum { enum Small e; };')
    path = config(work, header='enum.h', structs={'Enum': 'struct Enum'}, args=['-fshort-enums'])
    assert 'e: u8' in generate(path).stdout.decode()


def rejections(work):
    cases = [
        ('union U { _Bool b; char c; }; struct Bad { union U u; };', 'struct Bad', None, 'union field'),
        ('struct S { _Bool b; }; union Bad { struct S s; int n; };', 'union Bad', None, 'union field'),
        ('union Bad { const int n; int m; };', 'union Bad', None, 'union field'),
        ('union Bad { int n; struct { int x; }; };', 'union Bad', None, 'anonymous'),
        ('union Bad { int n; } __attribute__((packed));', 'union Bad', None, 'attributes'),
        ('struct Bad { unsigned int bit:3; };', 'struct Bad', None, 'bitfields'),
        ('struct __attribute__((packed)) Bad { char c; int n; };', 'struct Bad', None, 'attributes'),
        ('struct Bad { int n; char tail[]; };', 'struct Bad', None, 'INCOMPLETEARRAY'),
        ('struct Bad { long double n; };', 'struct Bad', None, 'LONGDOUBLE'),
        ('struct Bad { volatile int n; };', 'struct Bad', None, 'volatile'),
        ('struct Bad { _Atomic(int) n; };', 'struct Bad', None, 'ATOMIC'),
        ('struct Bad { int n __attribute__((aligned(16))); };', 'struct Bad', None, 'field attributes'),
        ('typedef int A __attribute__((aligned(16))); struct Bad { A a; };', 'struct Bad', None, 'layout mismatch'),
        ('typedef int A __attribute__((aligned(16))); void bad(A n);', None, 'bad', 'layout mismatch'),
        ('struct S { char n; }; typedef struct S Bad __attribute__((aligned(16)));', 'Bad', None, 'layout mismatch'),
        ('typedef int A __attribute__((aligned(16))); typedef A *AP; struct Bad { AP p; };', 'struct Bad', None, 'layout mismatch'),
        ('struct Bad { int value; int n[0]; };', 'struct Bad', None, 'zero-size'),
        ('struct Bad { int café; };', 'struct Bad', None, 'identifier'),
        ('struct Bad { __int128 n; };', 'struct Bad', None, 'INT128'),
        ('int bad(int) __attribute__((regparm(3)));', None, 'bad', 'function type attributes'),
        ('struct Bad {};', 'struct Bad', None, 'layout'),
        ('struct S { char n; }; typedef struct S A __attribute__((aligned(16))); void bad(A n);', None, 'bad', 'layout mismatch'),
        ('struct Missing; struct Missing bad(void);', None, 'bad', 'incomplete'),
        ('struct Bad;', 'struct Bad', None, 'incomplete'),
        ('struct Bad { struct { int x; }; };', 'struct Bad', None, 'anonymous'),
        ('int bad();', None, 'bad', 'prototype'),
        ('int bad(int) __attribute__((ms_abi));', None, 'bad', 'calling convention'),
        ('int bad(int *p __attribute__((pass_object_size(0))));', None, 'bad', 'parameter attributes'),
        ('static int bad(int n) { return n; }', None, 'bad', 'external declaration'),
        ('inline int bad(int n) { return n; }', None, 'bad', 'external declaration'),
        ('#define bad(n) (n)', None, 'bad', 'not found'),
        ('int other(void);', None, 'bad', 'not found'),
    ]
    output = work / 'untouched.scarp'
    for header, struct, function, expected in cases:
        (work / 'bad.h').write_text(header)
        path = config(work, header='bad.h', structs={'Bad': struct} if struct else {},
                      functions={'bad': function} if function else {})
        output.write_text('preserve this output\n')
        try:
            failed = generate(path, output=output, success=False)
        except AssertionError as exc:
            raise AssertionError(f'expected rejection for header: {header}\n{exc}') from exc
        diagnostic = failed.stderr.decode()
        assert expected.lower() in diagnostic.lower(), diagnostic
        assert failed.stdout == b''
        assert 'Traceback' not in diagnostic, diagnostic
        assert output.read_text() == 'preserve this output\n'
        if 'field' in diagnostic:
            assert 'bad.h:' in diagnostic, diagnostic
    # A layout-changing flag need not add a PackedAttr, so offsets must be checked.
    (work / 'bad.h').write_text('struct Bad { char c; int n; };')
    path = config(work, header='bad.h', structs={'Bad': 'struct Bad'}, args=['-fpack-struct=1'])
    assert b'layout mismatch' in generate(path, success=False).stderr
    for args in (['--target=i386-linux-gnu'], ['--target=x86_64-w64-windows-gnu']):
        path = config(work, header='bad.h', structs={'Bad': 'struct Bad'}, args=args)
        assert b'unsupported target' in generate(path, success=False).stderr
    path = config(work, header='does-not-exist.h', structs={'Bad': 'struct Bad'})
    assert b'header parsing failed' in generate(path, success=False).stderr
    # Requested names are reserved before automatic dependencies get their names.
    (work / 'bad.h').write_text('struct A { int n; }; struct B { struct A a; };')
    path = config(work, header='bad.h', structs={'A': 'struct B'})
    assert 'a: A_2' in generate(path).stdout.decode()
    # Duplicate external symbols are forbidden by SPEC-source-functions.
    (work / 'bad.h').write_text('int a(void) __asm__("same"); int b(void) __asm__("same");')
    path = config(work, header='bad.h', functions={'a': 'a', 'b': 'b'})
    assert b'duplicate linkage' in generate(path, success=False).stderr
    # Dependency failures are actionable diagnostics, without Python tracebacks.
    failure = run(TOOL, path, '--clang', work / 'missing-clang', success=False)
    assert b'Traceback' not in failure.stderr and b'missing-clang' in failure.stderr
    import os
    env = {**os.environ, 'LIBCLANG_LIBRARY_FILE': str(work / 'missing-libclang.so')}
    failure = run(TOOL, path, env=env, success=False)
    assert b'compatible libclang' in failure.stderr and b'Traceback' not in failure.stderr
    # Bad configuration and output handling should produce friendly failures.
    for text in ('module="x"\nheaders=[]',
                 'module="x"\nheaders=["x.h"]\nunknown=true',
                 'module="true"\nheaders=["x.h"]',
                 'module="x"\nheaders=["x.h"]\nclang_args=["-o", "oops"]',
                 'module="x"\nheaders=["x.h"]\n[functions]\nf="bad()"'):
        (work / 'bindings.toml').write_text(text)
        failure = generate(work / 'bindings.toml', success=False)
        assert failure.stdout == b'' and b'Traceback' not in failure.stderr


def glibc(compiler, work):
    (work / 'libc').mkdir()
    output = work / 'libc/lib.scarp'
    generate(ROOT / 'tools/c2scarp/examples/libc.toml', output=output)
    text = output.read_text()
    assert 'pub R _IO_FILE\n' in text
    compile_run(compiler, work, GLIBC_SOURCE, GLIBC_C)
    path = config(work, header='setjmp.h', functions={'save': '_setjmp', 'jump': 'longjmp'},
                  args=['-D_GNU_SOURCE'])
    text = generate(path).stdout.decode()
    assert 'attr(returns_twice) extern "_setjmp"' in text
    assert 'attr(noreturn) extern "longjmp"' in text
    # Feature macros can redirect linkage; preserve the actual C symbol.
    path = config(work, header='sys/stat.h', functions={'stat': 'stat'},
                  args=['-D_GNU_SOURCE', '-D_FILE_OFFSET_BITS=64'])
    assert 'extern "stat64"' in generate(path).stdout.decode()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    args = parser.parse_args()
    compiler = args.compiler.resolve()
    with tempfile.TemporaryDirectory(prefix='c2scarp-') as directory:
        work = Path(directory)
        positive(compiler, work)
        rejections(work)
        glibc(compiler, work)
    print('c2scarp: generation, rejection, C ABI and glibc checks passed')


if __name__ == '__main__':
    main()
