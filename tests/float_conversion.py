#!/usr/bin/env python3
"""Runtime conversion matrix against the host C floating environment and libm."""
import argparse
from pathlib import Path
import tempfile

from support import ROOT, BOOTSTRAP, run

INTS = [('i8', 'int8_t', 8, True), ('u8', 'uint8_t', 8, False),
        ('i16', 'int16_t', 16, True), ('u16', 'uint16_t', 16, False),
        ('i32', 'int32_t', 32, True), ('u32', 'uint32_t', 32, False),
        ('i64', 'int64_t', 64, True), ('u64', 'uint64_t', 64, False)]
FLOATS = [('f32', 'float'), ('f64', 'double')]
MODES = [('', None), ('_rne', 'FE_TONEAREST'), ('_rtz', 'FE_TOWARDZERO'),
         ('_rdn', 'FE_DOWNWARD'), ('_rup', 'FE_UPWARD')]


def sources(exact=True):
    """The conversions, in SCARP, and the C program that checks them. The value of an integer as a float is worked out
    from the exact long double, or, where the C library rounds that one way only (Android's), by the C compiler."""
    source = []
    c = [r'''
#define _GNU_SOURCE
#include <fenv.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <signal.h>
#include <sys/wait.h>
#include <sys/resource.h>
#include <sys/prctl.h>
#include <unistd.h>
static void fail(const char *name,long double input,long double got,long double expected) {
 fprintf(stderr,"%s input=%La got=%La expected=%La mode=%d\n",name,input,got,expected,fegetround()); exit(1);
}
static double inputs[]={-INFINITY,-0x1p64,-0x1p63,-2147483648.0,-128.9,-2.5,-1.5,-0.99,-0.0,
 0.0,0x1p-149,0.5,1.5,2.5,127.5,255.9,2147483647.5,0x1p63,0x1.fffffffffffffp63,0x1p64,INFINITY,NAN};
static int modes[]={FE_TONEAREST,FE_TOWARDZERO,FE_DOWNWARD,FE_UPWARD};
''']
    cases = []
    for source_type, csource in FLOATS:
        for dest, cdest, bits, signed in INTS:
            for suffix, explicit in MODES:
                name = f'convert_{dest}_{source_type}{suffix}'
                mode = f', {suffix[1:]}' if suffix else ''
                source.append(f'F {name}(v: {source_type}) -> {dest} export "{name}":\n\tret cvt({dest}, v{mode})')
                c.append(f'extern {cdest} {name}({csource});')
                lower = f'-0x1p{bits-1}L' if signed else '0.0L'
                upper = f'0x1p{bits-1 if signed else bits}L'
                cases.append(f'''
 for(unsigned v=0;v<sizeof inputs/sizeof *inputs;v++) {{
  fesetround(FE_TONEAREST); volatile {csource} input=({csource})inputs[v];
  fesetround({explicit or 'modes[mode]'}); long double rounded=rintl((long double)input);
  fesetround(modes[mode]);
  if(isfinite(input)&&rounded>={lower}&&rounded<{upper}) {{
   {cdest} got={name}(input),expected=({cdest})rounded;
   if(got!=expected) fail("{name}",input,got,expected);
   if(fegetround()!=modes[mode]) fail("rounding leaked: {name}",input,fegetround(),modes[mode]);
  }} else {{
   pid_t pid=fork(); if(pid<0) abort();
   if(pid==0) {{ signal(SIGILL,SIG_DFL); volatile {cdest} result={name}(input); (void)result; _exit(0); }}
   int status; if(waitpid(pid,&status,0)!=pid) abort();
   if(!WIFSIGNALED(status)||WTERMSIG(status)!=SIGILL) fail("missing trap: {name}",input,status,SIGILL);
  }}
 }}
''')
    for source_type, csource, _, signed in INTS:
        for dest, cdest in FLOATS:
            for suffix, explicit in MODES:
                name = f'convert_{dest}_{source_type}{suffix}'
                mode = f', {suffix[1:]}' if suffix else ''
                source.append(f'F {name}(v: {source_type}) -> {dest} export "{name}":\n\tret cvt({dest}, v{mode})')
                c.append(f'extern {cdest} {name}({csource});')
                # Exact long-double intermediates make the rounding oracle independent of the implementation's algorithm.
                values = ['0', '1', '-1' if signed else 'UINT64_MAX', 'INT64_MAX' if signed else 'UINT64_C(9223372036854775809)', 'INT64_MIN' if signed else 'UINT64_C(9007199254740993)']
                if source_type == 'u64':
                    # From 2^63 the conversion halves the value: ties of f64 and f32 there, and one above them, which
                    # round as they should only if the bit shifted out is kept.
                    values += ['UINT64_C(0x8000000000000400)', 'UINT64_C(0x8000000000000401)', 'UINT64_C(0x8000000000000c00)',
                               'UINT64_C(0x8000008000000000)', 'UINT64_C(0x8000008000000001)']
                cases.append(f'''
 {{ {csource} values[]={{ {','.join(f'({csource})({v})' for v in values)} }};
  for(unsigned v=0;v<sizeof values/sizeof *values;v++) {{
   volatile {csource} input=values[v]; fesetround({explicit or 'modes[mode]'});
   volatile {'long double' if exact else csource} exact=input; volatile {cdest} expected=({cdest})exact;
   fesetround(modes[mode]); {cdest} got={name}(input);
   if(got!=expected||signbit(got)!=signbit(expected)) fail("{name}",input,got,expected);
   if(fegetround()!=modes[mode]) fail("rounding leaked: {name}",input,fegetround(),modes[mode]);
  }}
 }}
''')
    c.append('int main(void) { struct rlimit core={0,0}; if(setrlimit(RLIMIT_CORE,&core)||prctl(PR_SET_DUMPABLE,0)) abort(); for(unsigned mode=0;mode<4;mode++) {')
    c.extend(cases)
    c.append('} return fesetround(FE_TONEAREST); }')
    return 'unit conversions\n\n' + '\n\n'.join(source) + '\n', '\n'.join(c)+'\n'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    source, c = sources()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='float-conversion-', dir=ROOT/'out') as td:
        work = Path(td)
        entry = work/'main.scarp'; entry.write_text(source)
        harness = work/'oracle.c'; harness.write_text(c)
        obj = work/'main.o'
        run(compiler, entry, '-o', obj, '--no-cache')
        for optimize in ('-O0', '-O2'):
            exe = work/'oracle'
            run('cc', optimize, '-frounding-math', '-ffp-contract=off', harness, obj, '-lm', '-o', exe)
            run(exe)
    print('float conversion: f32/f64, all integer widths, five modes, caller environment and invalid traps passed C O0/O2')


if __name__ == '__main__':
    main()
