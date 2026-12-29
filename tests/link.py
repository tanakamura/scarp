#!/usr/bin/env python3
"""The link of x86-64 executables: scarpc --emit=exe and static-exe, and scarp-driver. What they make runs as what cc
makes of the same inputs does. A case that needs a tool the machine does not have (g++, musl, strace, gdb) is named as
skipped."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import tempfile
import time

from spec_examples import companion_path, load_examples
from support import ROOT, BOOTSTRAP

HERE = ROOT/'tests/link'
CASES = []


class Skip(Exception):
    pass


def case(f):
    CASES.append((f.__name__, f))
    return f


def need(*tools):
    for tool in tools:
        if not shutil.which(tool):
            raise Skip(tool)


class Tools:
    def __init__(self, compiler, driver, work):
        self.scarpc, self.driver_path, self.top = compiler, driver, work

    def at(self, name):
        t = Tools(self.scarpc, self.driver_path, self.top)
        t.work = self.top/re.sub(r'\W', '_', name)
        t.work.mkdir()
        return t

    def run(self, *args, status=0, env=None, data=None, cwd=None):
        p = subprocess.run(list(map(str, args)), cwd=cwd or self.work, env=env, input=data, capture_output=True, timeout=60)
        if status is not None and p.returncode != status:
            raise AssertionError(f'{" ".join(map(str, args))}\nexit {p.returncode}, not {status}\n'
                                 + (p.stdout+p.stderr).decode(errors='replace')[-3000:])
        return p

    def driver(self, *args, **options):
        return self.run(self.driver_path, '--scarpc', self.scarpc, *args, **options)

    def cc(self, source, *flags, out=None, text=None):
        """Compile C or C++ (text: the source itself) to an object."""
        path = self.work/source if text is not None else HERE/source
        if text is not None:
            path.write_text(text)
        out = self.work/(out or path.stem+'.o')
        self.run('g++' if path.suffix == '.cc' else 'cc', '-w', *flags, '-c', path, '-o', out)
        return out

    def scarp(self, source, out='main.o', text=None):
        path = self.work/source if text is not None else source
        if text is not None:
            path.write_text(text)
        self.run(self.scarpc, path, '-o', self.work/out, '--no-cache')
        return self.work/out

    def fails(self, *words, args):
        """The driver or scarpc stops with a diagnostic that has the words, and leaves no output."""
        out = self.work/'refused'
        p = self.driver(*args, '-o', out, status=None)
        assert p.returncode in (1, 2), p
        text = p.stderr.decode()
        for word in words:
            assert word in text, f'{word!r} is not in: {text}'
        assert not out.exists(), 'an output was left'
        return text


def result(t, *command, data=None, cwd=None):
    p = t.run(*command, status=None, data=data, cwd=cwd)
    return p.returncode, p.stdout, p.stderr


def same(t, inputs, *, reference=(), run=(), data=None, driver=None, cwd=None):
    """Link the inputs with the driver and with cc; both programs do the same."""
    mine, other = t.work/'mine'/'program', t.work/'other'/'program'
    mine.parent.mkdir(exist_ok=True), other.parent.mkdir(exist_ok=True)
    t.driver(*(driver or inputs), '--no-cache', '-o', mine)
    t.run('g++' if '-lstdc++' in inputs else 'cc', *inputs, *reference, '-o', other)
    a, b = result(t, mine, *run, data=data, cwd=cwd), result(t, other, *run, data=data, cwd=cwd)
    assert a == b, f'{a}\n is not what cc gives:\n{b}'
    well_formed(t, mine)
    return mine


def well_formed(t, path):
    p = t.run('readelf', '-aW', path, env={**os.environ, 'LC_ALL': 'C'})
    text = p.stdout.decode(errors='replace')
    assert not re.search('warning|error', p.stderr.decode(), re.I), p.stderr.decode()
    loads = re.findall(r'^\s+LOAD\s+(\S+)\s+(\S+)\s+\S+\s+\S+\s+\S+\s+(R?)\s?(W?)\s?(E?)\s+(\S+)$', text, re.M)
    assert loads, text
    for at, address, _, w, x, align in loads:
        assert not (w and x), 'a segment that is written and run'
        assert (int(at, 16)-int(address, 16)) % int(align, 16) == 0
    assert re.search(r'GNU_STACK.*RW ', text), 'the stack can be run'
    # FreeBSD's dynamic linker takes the relocations of calls only in the table of their own.
    for name, table in re.findall(r"^Relocation section '(\S+)'(.*?)(?:\n\n|\Z)", text, re.M | re.S):
        assert name != '.rela.dyn' or not re.search('JUMP_SLO|IRELATIV', table), 'calls in .rela.dyn'
    return text


# ---- against cc

def fixture(name):
    def f(t):
        source = ROOT/f'tests/run/{name}.scarp'
        t.run('python3', ROOT/'runtime/build.py', '--compiler', t.scarpc, '--out', t.work/'runtime.o')
        inputs = [t.scarp(source)]
        if source.with_suffix('.c').is_file():
            t.run('cc', '-std=c11', '-O1', '-c', source.with_suffix('.c'), '-o', t.work/'companion.o')
            inputs.append(t.work/'companion.o')
        inputs.append(t.work/'runtime.o')
        same(t, inputs, driver=[source, *inputs[1:]])
    return f


for path in sorted((ROOT/'tests/run').glob('*.scarp')):
    CASES.append(('run/'+path.stem, fixture(path.stem)))


def example(e):
    def f(t):
        inputs = [t.scarp(e['path'])]
        if companion_path(e):
            t.run('cc', '-std=c11', '-O2', '-c', companion_path(e), '-o', t.work/'companion.o')
            inputs.append(t.work/'companion.o')
        same(t, inputs, driver=[e['path'], *inputs[1:]])
    return f


for e in load_examples():
    if not e['fixture'] and e['metadata']['Expect'] in ('run', 'trap'):
        CASES.append(('spec/'+e['id'], example(e)))


@case
def aobench(t):
    main = ROOT/'examples/aobench/main.scarp'
    same(t, [t.scarp(main), '-lm'], driver=[main, '-lm'])


@case
def json(t):
    main = ROOT/'examples/json/scarp/main.scarp'
    for f in sorted((ROOT/'examples/json/fixtures').iterdir())[:4]:
        shutil.rmtree(t.work/'mine', ignore_errors=True)
        same(t, [t.scarp(main)], driver=[main], run=[f])


@case
def clox(t):
    main = ROOT/'examples/clox/scarp/main.scarp'
    for f in sorted((ROOT/'examples/clox/scarp/fixtures').rglob('*.lox'))[:4]:
        same(t, [t.scarp(main)], driver=[main], run=[f])


@case
def libc_by_address(t):
    same(t, [t.scarp(HERE/'uses_libc.scarp')], driver=[HERE/'uses_libc.scarp'])


@case
def source_and_object(t):
    """A source linked at once and its object linked later have the same bytes in memory."""
    for i, main in enumerate((ROOT/'examples/aobench/main.scarp', HERE/'uses_libc.scarp', ROOT/'scarpc/driver.scarp')):
        a, b = t.work/f'{i}.a', t.work/f'{i}.b'
        t.driver(main, '-lm', '-o', a)
        t.driver(t.scarp(main), '-lm', '-o', b)
        assert loaded(a) == loaded(b)


def loaded(path):
    data = path.read_bytes()
    at, count = struct.unpack_from('<Q', data, 32)[0], struct.unpack_from('<H', data, 56)[0]
    result = []
    for i in range(count):
        kind, flags, offset, address, _, size, memory, _ = struct.unpack_from('<IIQQQQQQ', data, at+i*56)
        if kind == 1:
            # The header says where the table of sections is, which is after the symbols.
            bytes_ = data[offset:offset+size]
            result.append((flags, address, memory, bytes_[64:] if offset == 0 else bytes_))
    return result


@case
def itself(t):
    """scarpc linked by scarpc compiles scarpc as scarpc does."""
    main = ROOT/'scarpc/main.scarp'
    t.driver(main, '-lm', '-o', t.work/'scarpc')
    well_formed(t, t.work/'scarpc')
    t.run(t.scarpc, main, '--no-cache', '-o', t.work/'a.o')
    t.run(t.work/'scarpc', main, '--no-cache', '-o', t.work/'b.o')
    assert (t.work/'a.o').read_bytes() == (t.work/'b.o').read_bytes()
    t.run(t.work/'scarpc', '--emit=exe', '--interp', '/x', main, '-o', t.work/'c', status=2)


# ---- C and C++

FLAGS = (['-O0'], ['-O2', '-g'], ['-O2', '-fno-plt'], ['-O2', '-fPIC', '-mtls-dialect=gnu2'], ['-O1', '-fPIC', '-mtls-dialect=gnu'],
         ['-O2', '-g', '-gz=none', '-ffunction-sections', '-fdata-sections'], ['-O1', '-fcommon', '-fno-asynchronous-unwind-tables'])


def c_program(flags):
    def f(t):
        t.run('cc', '-shared', '-fPIC', HERE/'c_library.c', '-o', t.work/'liblib.so')
        o = t.cc('c_program.c', *flags)
        same(t, [o, '-L.', '-llib'], driver=['--rpath', t.work, o, '-L', t.work, '-llib'], reference=[f'-Wl,-rpath,{t.work}'])
    return f


def cpp_program(flags):
    def f(t):
        need('g++')
        same(t, [t.cc('exceptions.cc', *flags), t.cc('thrower.cc', *flags), '-lstdc++', '-lm'])
    return f


def static_libc():
    if not Path(subprocess.run(['cc', '-print-file-name=libc.a'], capture_output=True, text=True).stdout.strip()).is_absolute():
        raise Skip('libc.a')


def static(t, inputs, **options):
    program = same(t, ['-static', *inputs], **options)
    text = well_formed(t, program)
    assert 'NEEDED' not in text and 'INTERP' not in text, text
    return program


def static_c(flags):
    def f(t):
        static_libc()
        static(t, [t.cc('c_program.c', *flags), t.cc('c_library.c', *flags)])
        aligned = t.cc('tls_alignment.c', *flags)
        static(t, [aligned])
        same(t, [aligned])
    return f


def static_cpp(flags):
    def f(t):
        need('g++')
        static_libc()
        static(t, [t.cc('exceptions.cc', *flags), t.cc('thrower.cc', *flags), '-lstdc++', '-lm'])
    return f


@case
def static_standard_library(t):
    need('g++')
    static_libc()
    o = t.cc('standard_library.cc', '-O2')
    static(t, [o, '-lstdc++', '-lm'])
    same(t, [o, '-lstdc++', '-lm'])


@case
def static_scarp(t):
    static_libc()
    main = HERE/'uses_libc.scarp'
    static(t, [t.scarp(main)], driver=['-static', main])
    main = ROOT/'scarpc/main.scarp'
    t.driver('-static', main, '-lm', '-o', 'scarpc')
    for i, compiler in enumerate((t.scarpc, t.work/'scarpc')):
        t.run(compiler, main, '--no-cache', '-o', f'{i}.o')
    assert (t.work/'0.o').read_bytes() == (t.work/'1.o').read_bytes()


for flags in FLAGS:
    CASES.append(('c '+' '.join(flags), c_program(flags)))
    CASES.append(('static c '+' '.join(flags), static_c(flags)))
    if '-fno-asynchronous-unwind-tables' not in flags:
        CASES.append(('c++ '+' '.join(flags), cpp_program(flags)))
        CASES.append(('static c++ '+' '.join(flags), static_cpp(flags)))


@case
def archives(t):
    """Two archives that need each other, a member with a long name, a weak reference that takes no member, a member that
    is taken once, and all of an archive."""
    main = t.cc('main.c', text='''#include <stdio.h>
int a(int); __attribute__((weak)) int only_weak(void);
int main(void){ printf("%d %d\\n", a(3), only_weak!=0); return 0; }''')
    a = t.cc('a.c', text='int b(int); int a(int x){ return x ? b(x-1)+1 : 100; }')
    b = t.cc('a_member_with_a_name_longer_than_sixteen.c', text='int a(int); int b(int x){ return a(x)+10; }')
    c = t.cc('c.c', text='#include <stdio.h>\nint only_weak(void){ return 1; }\n__attribute__((constructor)) static void k(void){ puts("whole"); }')
    for kind in ('rcs', 'rcsT'):
        for name, members in (('one', [a]), ('two', [b, c])):
            (t.work/f'lib{name}.a').unlink(missing_ok=True)
            t.run('ar', kind, f'lib{name}.a', *(m.name for m in members))
        same(t, [main, '-L.', '-Wl,--start-group', '-lone', '-ltwo', '-Wl,--end-group'],
             driver=[main, '-L.', '--start-group', '-lone', '-ltwo', '--end-group'])
        same(t, [main, '-L.', '-Wl,--whole-archive', '-lone', '-ltwo', '-Wl,--no-whole-archive'],
             driver=[main, '-L.', '--whole-archive', '-lone', '-ltwo', '--no-whole-archive'])
    t.fails('undefined symbol a', args=['-L.', '-lone', '-ltwo', main])


@case
def plugins(t):
    """A library opened by the program calls it back: --export-dynamic."""
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', t.work/'plugin.so', data=b'int host(int); int plug(int x){ return host(x)*2; }')
    main = t.cc('main.c', text='''#include <dlfcn.h>
#include <stdio.h>
int host(int x){ return x+1; }
int main(void){ void*h=dlopen("./plugin.so",RTLD_NOW); if(!h){ puts("no"); return 1; }
 int(*f)(int)=dlsym(h,"plug"); printf("%d\\n", f(20)); return 0; }''')
    same(t, [main], reference=['-rdynamic'], driver=['--export-dynamic', main])


@case
def shared_libraries(t):
    """A library with versions, one without a soname, one as needed that nothing needs, and RUNPATH."""
    (t.work/'v.map').write_text('V1 { global: f; local: *; }; V2 { global: g; } V1;')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-Wl,--version-script=v.map', '-o', 'libv.so', '-Wl,-soname,libv.so.1',
          data=b'int f(void){return 1;} int g(void){return 2;}')
    shutil.copy(t.work/'libv.so', t.work/'libv.so.1')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libplain.so', data=b'int p[2]={3,4};')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libunused.so', data=b'int unused(void){return 1;}')
    main = t.cc('main.c', '-fPIE', text='extern int p[2]; int f(void),g(void); int main(void){ return f()+g()*10+p[1]*20; }')
    names = ['-lv', '-lplain']
    program = same(t, [main, '-L.', *names], reference=[f'-Wl,-rpath,{t.work}'],
                   driver=[main, '-L.', *names, '--as-needed', '-lunused', '--no-as-needed', '--rpath', t.work])
    text = well_formed(t, program)
    assert re.findall(r'\(NEEDED\).*\[(.*)\]', text) == ['libv.so.1', 'libplain.so', 'libc.so.6'], text
    assert f'[{t.work}]' in text and 'V2' in text


@case
def musl(t):
    lib = Path('/usr/lib/musl/lib')
    if not (lib/'Scrt1.o').is_file():
        raise Skip('musl')
    main = t.scarp('main.scarp', text='unit main\n\nF puts(s: *const u8) -> i32 extern "puts"\n\nF main() -> i32 export "main":\n\tputs("musl\\0".data)\n\tret 3\n')
    t.driver(main, '--libc=musl', '-o', t.work/'program')
    assert result(t, t.work/'program') == (3, b'musl\n', b'')
    assert re.findall(r'\(NEEDED\).*\[(.*)\]', well_formed(t, t.work/'program')) == ['libc.so']
    t.driver('-static', main, '--libc=musl', '-o', 'program')
    assert result(t, t.work/'program') == (3, b'musl\n', b'') and 'NEEDED' not in well_formed(t, t.work/'program')
    need('musl-gcc')
    for flags in ([], ['-fPIC', '-mtls-dialect=gnu2'], ['-fPIC', '-mtls-dialect=gnu']):
        t.run('musl-gcc', '-O2', *flags, '-c', HERE/'tls_alignment.c', '-o', 'tls.o')
        t.driver('-static', 'tls.o', '--libc=musl', '-o', 'mine')
        t.run('musl-gcc', '-static', 'tls.o', '-o', 'other')
        assert result(t, t.work/'mine') == result(t, t.work/'other')


# ---- the program without a C library

@case
def no_libc(t):
    out = t.work/'program'
    t.driver('--libc=none', HERE/'nolibc.scarp', '-o', out)
    assert t.run(out, 'a', 'bcd', status=42, env={'X': '1'}).stdout == b'hello\na\nbcd\n'
    text = well_formed(t, out)
    assert 'NEEDED' not in text and 'INTERP' not in text and 'EXEC (' in text, text
    # Objects and archives go along; C needs only what it calls.
    c = t.cc('extra.c', '-O2', '-fno-stack-protector', text='static int k=4; int twice(int x){ return x*2+k; }')
    t.run('ar', 'rcs', 'libextra.a', c)
    main = 'unit main\n\nF twice(x: i32) -> i32 extern "twice"\n\nF main() -> i32 export "main":\n\tret twice(5)\n'
    (t.work/'main.scarp').write_text(main)
    t.driver('--libc=none', t.work/'main.scarp', '-L.', '-lextra', '-o', out)
    t.run(out, status=14)
    t.fails('needs a C library', args=['--libc=none', t.cc('tls.c', text='__thread int k; int main(void){ return k; }')])
    t.run(t.scarpc, '--emit=static-exe', '--builtin-start', c, '-o', 'never', status=2)


# ---- the driver

@case
def order_of_cc(t):
    """The start files and libraries are those of cc, in its order."""
    start_files(t)
    static_libc()
    start_files(t, '-static')


def start_files(t, *mode, cc='cc', target=()):
    main = t.cc('main.c', text='int main(void){return 0;}')
    text = t.run(cc, *mode, '-###', main, '-lm', '-o', 'x', env={**os.environ, 'LC_ALL': 'C'}).stderr.decode().splitlines()
    text = next((x for x in text if 'crti.o' in x), None)
    if text is None:
        raise Skip('cc -###')
    words = {'-lm': 'libm', '-lc': 'libc', '-lgcc': 'libgcc.a', '-lgcc_s': 'libgcc_s',
             '-lgcc_s_asneeded': 'libgcc_s', '-lgcc_eh': 'libgcc_eh'}
    theirs = [words.get(w) or Path(w).name for w in text.replace('"', '').split() if w in words or w.endswith('.o')]
    mine = []
    for w in t.driver(*mode, *target, '--dry-run', main, '-lm', '-o', 'x').stdout.decode().split():
        name = Path(w).name
        word = name if name.endswith('.o') or name == 'libgcc.a' else re.split(r'[.-]', name)[0]
        if word in ('libm', 'libc', 'libgcc_s', 'libgcc_eh') or word == name and (name.endswith('.o') or name == 'libgcc.a'):
            mine.append(word)
    # How often libgcc is named is not compared: libgcc_s.so is a script that names libgcc.a too, and cc names libgcc_s
    # again after libc, which means nothing to scarpc: it looks in the shared libraries once, after every input.
    squeeze = lambda v: [w for i, w in enumerate(v) if not w.startswith('libgcc') or w not in v[:i]]
    assert squeeze(mine) == squeeze(theirs), f'{mine}\n{theirs}'


@case
def driver_options(t):
    show = lambda *args, **o: t.driver('--dry-run', *args, **o).stdout.decode().split()
    o = t.cc('one.c', text='int one(void){return 1;}')
    t.run('ar', 'rcs', 'libone.a', o)
    t.run('cc', '-shared', o, '-o', 'libone.so')
    assert './libone.so' in show('-L.', '-lone', '-o', 'x')
    assert './libone.a' in show('-L.', '-Bstatic', '-lone', '-Bdynamic', '-o', 'x')
    assert './libone.a' in show('-L', '.', '-l:libone.a', '-o', 'x')
    assert './libone.a' in show('-L.', '-l', 'one', '--libc=none', '-o', 'x')
    # What the driver does not know goes to scarpc where it stands.
    line = show('a.scarp', '--jobs=3', 'b.o', '--link-map', 'm', '-o', '-strange')
    at = line.index('a.scarp')
    assert line[at:at+7] == ['a.scarp', '--jobs=3', 'b.o', '--link-map', 'm', '-o', '-strange'], line
    # A linker script that is broken, or that loops.
    (t.work/'libloop.so').write_text('INPUT ( libloop.so )')
    (t.work/'libopen.so').write_text('/* a comment */ GROUP ( libone.a')
    (t.work/'libodd.so').write_text('SECTIONS { }')
    for name, word in (('loop', 'name each other'), ('open', 'without its end'), ('odd', 'SECTIONS'), ('missing', 'no library')):
        t.fails(word, args=['-L.', f'-l{name}'])
    for words, args in ((['wrong: no C library'], ['--libc=wrong']), (['already x86_64'], ['--arch=x86_64', '--target=aarch64-linux']),
                        (['already glibc'], ['--libc', 'glibc', '--target=x86_64-pc-linux-musl']), (['no machine of a program'], ['--arch=riscv64']),
                        (['not a static one'], ['-static', '--dynamic-linker=/x']), (['with a C library'], ['--libc=none', '--gcc-dir=/x']),
                        (['no GCC for the target there'], ['--gcc-dir', t.work]), (['cannot be read yet'], ['--sysroot=ssh://host'])):
        t.fails(*words, args=[*args, o])
    # The C library is the one of the start files, whatever is in the directories of -L.
    (t.work/'own').mkdir()
    shutil.copy(t.work/'libone.so', t.work/'own/libc.so')
    assert not any('own/libc' in w for w in show('-Lown', o, '-o', 'x'))
    # -L=DIR is in the sysroot.
    shutil.copy(t.work/'libone.a', t.work/'own')
    line = t.driver('--dry-run', '--libc=none', f'--sysroot={t.work}/', '-L=/own', '-L=own', '-lone', '-o', 'x').stdout.decode().split()
    assert f'{t.work}/own/libone.a' in line, line
    p = t.driver('-v', '--libc=none', HERE/'nolibc.scarp', '-o', 'x')
    assert b'--builtin-start' in p.stderr


@case
def sysroot(t):
    """The C library of another directory with the GCC of this system, and without cc and ld on the PATH."""
    lib = t.work/'root/usr/lib'
    lib.mkdir(parents=True)
    found = {Path(w).name: w for w in t.driver('--dry-run', 'x.o', '-o', 'x').stdout.decode().split()}
    for name in ('Scrt1.o', 'crti.o', 'crtn.o', 'libc.so.6', 'libc_nonshared.a', 'ld-linux-x86-64.so.2'):
        shutil.copy(found[name], lib/name)
    shutil.copy(Path(found['Scrt1.o']).with_name('crt1.o'), lib)
    (lib/'libc.so').write_text('OUTPUT_FORMAT(elf64-x86-64)\nGROUP ( /usr/lib/libc.so.6 /usr/lib/libc_nonshared.a  AS_NEEDED ( /usr/lib/ld-linux-x86-64.so.2 ) )\n')
    p = t.driver('-v', '--sysroot', t.work/'root', HERE/'uses_libc.scarp', '-o', 'program', env={'PATH': '/none', 'HOME': str(t.work)})
    others = [w for w in p.stderr.decode().split() if w.startswith(('/usr', '/lib')) and '/gcc/' not in w]
    assert not others, others
    assert result(t, t.work/'program')[0] == 5
    # The libraries beside this system's GCC are not of the sysroot.
    t.fails('no library for -lstdc++', args=['--sysroot', t.work/'root', '-lstdc++', 'x.o'])


@case
def newest_gcc(t):
    """The newest GCC is found in either directory that systems keep it in."""
    tree(t.work/'root', libc_files('usr/lib'))
    def gcc(place, version):
        tree(t.work/'root', gcc_files(f'usr/{place}/gcc/x86_64-any-linux/{version}'))
        line = t.driver('--dry-run', '--sysroot', t.work/'root', 'x.o', '-o', 'x')
        return next(w for w in line.stdout.decode().split() if w.endswith('crtbeginS.o'))
    assert '/lib64/gcc/x86_64-any-linux/9/' in gcc('lib64', '9')
    assert '/lib/gcc/x86_64-any-linux/10.2/' in gcc('lib', '10.2')
    assert '/lib/gcc/x86_64-any-linux/10.2/' in gcc('lib64', '10')
    assert '/lib64/gcc/x86_64-any-linux/11/' in gcc('lib64', '11')
    chosen = t.work/'root/usr/lib64/gcc/x86_64-any-linux/9'
    line = t.driver('--dry-run', '--sysroot', t.work/'root', '--gcc-dir', chosen, 'x.o', '-o', 'x').stdout.decode()
    assert f'{chosen}/crtbeginS.o' in line and '/11/' not in line


X86, ARM, I386 = (2, 62), (2, 183), (1, 3)


def elf(machine, system=0):
    """The header of an ELF file, which is all that the driver reads."""
    return b'\x7fELF'+bytes([machine[0], 1, 1, system])+bytes(8)+struct.pack('<HHI', 3, machine[1], 1)+bytes(40)


def archive(*members):
    out = b'!<arch>\n'
    for name, data in members:
        out += f'{name:<16}{0:<12}{0:<6}{0:<6}{644:<8}{len(data):<10}`\n'.encode()+data+b'\n'*(len(data) % 2)
    return out


def tree(top, files):
    """Files by their names: bytes, text, or a Path for a symbolic link."""
    for name, data in files.items():
        path = top/name
        path.parent.mkdir(parents=True, exist_ok=True)
        if isinstance(data, Path):
            path.symlink_to(data)
        else:
            path.write_bytes(data.encode() if isinstance(data, str) else data)
    return top


def libc_files(at, machine=X86, script=None, musl=False, freebsd=False):
    e = elf(machine, 9 if freebsd else 0)
    files = {f'{at}/{n}': e for n in ('Scrt1.o', 'crt1.o', 'crti.o', 'crtn.o')} | {f'{at}/libc.a': archive(('/', b'\0'*4), ('a.o/', e))}
    if musl:
        return files | {f'{at}/libc.so': e}
    if freebsd:
        return files | {f'{at}/libc.so': script}
    return files | {f'{at}/libc.so.6': e, f'{at}/libc.so': script or f'/* GNU ld script */ GROUP ( /{at}/libc.so.6 )'}


def gcc_files(at, machine=X86):
    e = elf(machine)
    return {f'{at}/{n}': e for n in ('crtbeginS.o', 'crtbeginT.o', 'crtendS.o', 'crtend.o')} | {f'{at}/{n}': archive(('a.o/', e)) for n in ('libgcc.a', 'libgcc_eh.a')}


def in_root(t, name, files):
    """The driver on a system that has just these files: what it makes of a command line, or its message."""
    need('unshare', 'chroot')
    top = tree(t.work/name, files)
    if not (t.work/'driver').exists():
        t.driver('-static', ROOT/'scarpc/driver.scarp', '-o', t.work/'driver')
    shutil.copy(t.work/'driver', top/'driver')
    if t.run('unshare', '-r', 'chroot', top, '/driver', status=None).stderr[:13] != b'scarp-driver:':
        raise Skip('unprivileged chroot')
    def show(*args):
        p = t.run('unshare', '-r', 'chroot', top, '/driver', '--scarpc', '/scarpc', '--dry-run', *args, 'x.o', '-o', 'x', status=None)
        return (p.stdout+p.stderr).decode()
    return show


CROSS = 'aarch64-linux-gnu-'


@case
def cross_order(t):
    """For another machine: what cc for it takes, and its ld makes the same of the driver's command."""
    need(CROSS+'gcc')
    start_files(t, cc=CROSS+'gcc', target=['--target=aarch64-linux'])
    start_files(t, '-static', cc=CROSS+'gcc', target=['--target=aarch64-linux-gnu'])
    t.run(CROSS+'gcc', '-O2', '-c', '-x', 'c', '-', '-o', 'main.o', data=b'#include <stdio.h>\n#include <math.h>\nint main(int n, char **v){ printf("%f\\n", sin(n)); return 0; }')
    for mode, flags in ((), ('-pie',)), (('-static',), ('-static',)):
        line = t.driver(*mode, '--target=aarch64-unknown-linux-gnu', '--dry-run', 'main.o', '-lm', '-o', 'mine').stdout.decode().split()[1:]
        assert line[0] == '--target=aarch64-linux' and not any(re.match(r'(/usr)?/lib(64)?/[^/]*$', w) for w in line), line
        line = [w.replace('--interp=', '--dynamic-linker=') for w in line if not re.match('--(target|emit|needed-name)=', w)]
        t.run(CROSS+'ld', '--eh-frame-hdr', *flags, *line)
        t.run(CROSS+'gcc', *mode, 'main.o', '-lm', '-o', 'theirs')
        facts = [re.findall(r'\(NEEDED\).*|interpreter: .*|(?<=Entry point address: ).*(?=x)|Machine:.*', t.run('readelf', '-hld', name, env={**os.environ, 'LC_ALL': 'C'}).stdout.decode()) for name in ('mine', 'theirs')]
        assert facts[0] == facts[1] and len(facts[0]) > 1, facts


def has(text, *words, no=()):
    for w in words:
        assert w in text, f'{w!r} is not in: {text}'
    for w in no:
        assert w not in text, f'{w!r} is in: {text}'


# The places of the files are those of docs/implementation_note/toolchain-layouts.md.

@case
def layout_arch(t):
    show = in_root(t, 'arch', libc_files('usr/lib') | libc_files('usr/lib32', I386) | {'usr/lib64': Path('lib'), 'lib': Path('usr/lib'), 'lib64': Path('usr/lib')}
                   | gcc_files('usr/lib/gcc/x86_64-pc-linux-gnu/16') | gcc_files('usr/lib/gcc/x86_64-pc-linux-gnu/15.3.0')
                   | libc_files('usr/lib/musl/lib', musl=True)
                   | libc_files('usr/aarch64-linux-gnu/lib', ARM, 'GROUP ( /lib/libc.so.6 )') | {'usr/aarch64-linux-gnu/lib64': Path('lib')}
                   | gcc_files('usr/lib/gcc/aarch64-linux-gnu/16.2.0', ARM)
                   | {'usr/lib/libz.so': elf(X86), 'usr/lib32/libz.so': elf(I386), 'usr/lib32/libold.a': archive(('a.o/', elf(I386)))})
    has(show(), '/lib64/ld-linux-x86-64.so.2', ' /usr/lib64/Scrt1.o', '/usr/lib/gcc/x86_64-pc-linux-gnu/16/crtbeginS.o', no=['musl', '--target'])
    has(show('--libc=musl'), '--interp=/lib/ld-musl-x86_64.so.1', ' /usr/lib/musl/lib/Scrt1.o', ' /usr/lib/musl/lib/libc.so', '/16/libgcc_eh.a', no=['/usr/lib/Scrt1', 'libc.so.6'])
    has(show('--arch=aarch64'), '--target=aarch64-linux', '--interp=/lib/ld-linux-aarch64.so.1', ' /usr/aarch64-linux-gnu/lib/libc.so.6', '/usr/lib/gcc/aarch64-linux-gnu/16.2.0/crtbeginS.o', no=['x86_64'])
    # A library of another machine is passed over, and named when there is no other.
    has(show('-L/usr/lib32', '-lz'), ' /usr/lib64/libz.so', no=['lib32'])
    has(show('-L/usr/lib32', '-lold'), 'no library for -lold', 'for another machine: /usr/lib32/libold.a')
    has(show('--arch=aarch64', '-L/usr/lib', '-lz'), 'no library for -lz', 'for another machine: /usr/lib/libz.so')
    has(show('--arch=aarch64', '--libc=musl'), 'no start files (crt1.o) of a C library for aarch64 with musl in / /usr/aarch64-linux-gnu', '--sysroot')


@case
def layout_debian(t):
    cross = libc_files('usr/aarch64-linux-gnu/lib', ARM, 'GROUP ( /usr/aarch64-linux-gnu/lib/libc.so.6 )') | gcc_files('usr/lib/gcc-cross/aarch64-linux-gnu/14', ARM)
    multi = libc_files('usr/lib/aarch64-linux-gnu', ARM) | {'usr/lib/aarch64-linux-gnu/libz.so': elf(ARM)}
    musl = libc_files('usr/lib/aarch64-linux-musl', ARM, musl=True)
    native = libc_files('usr/lib/x86_64-linux-gnu') | gcc_files('usr/lib/gcc/x86_64-linux-gnu/14') | {'lib': Path('usr/lib')} | libc_files('usr/lib/x86_64-linux-musl', musl=True)
    arm = ' /usr/aarch64-linux-gnu/lib/Scrt1.o'
    show = in_root(t, 'cross', native | cross)
    has(show(), ' /usr/lib/x86_64-linux-gnu/Scrt1.o', no=['musl', 'aarch64'])
    has(show('--target=x86_64-linux-musl'), ' /usr/lib/x86_64-linux-musl/libc.so', '/14/libgcc_eh.a')
    has(show('--arch=aarch64'), arm, ' /usr/aarch64-linux-gnu/lib/libc.so.6', '/gcc-cross/aarch64-linux-gnu/14/crtbeginS.o')
    has(show('--arch=aarch64', '--sysroot=/usr/aarch64-linux-gnu'), arm, ' /usr/aarch64-linux-gnu/lib/libc.so.6')
    # Another package does not change the C library; one that has more than it is before the cross compiler's.
    show = in_root(t, 'musl', native | cross | musl)
    has(show('--arch=aarch64'), arm, no=['musl'])
    has(show('--arch=aarch64', '--libc=musl'), ' /usr/lib/aarch64-linux-musl/libc.so', '/14/libgcc_eh.a', 'ld-musl-aarch64', no=['gnu/lib/'])
    show = in_root(t, 'multiarch', native | cross | multi | musl)
    has(show('--arch=aarch64', '-lz'), ' /usr/lib/aarch64-linux-gnu/Scrt1.o', ' /usr/lib/aarch64-linux-gnu/libz.so', '/gcc-cross/', no=[arm])
    # The machine comes before the C library: of two, neither is taken for the other.
    has(show('--sysroot=/', '--libc=musl'), 'for x86_64 and for aarch64: --arch')


@case
def layout_fedora(t):
    inner = 'usr/aarch64-redhat-linux/sys-root'
    show = in_root(t, 'fedora', libc_files('usr/lib64') | libc_files('usr/lib', I386) | {'lib64': Path('usr/lib64'), 'lib': Path('usr/lib')}
                   | gcc_files('usr/lib/gcc/x86_64-redhat-linux/16') | gcc_files('usr/lib/gcc/aarch64-linux-gnu/16', ARM)
                   | libc_files(inner+'/fc44/usr/lib64', ARM, 'GROUP ( /usr/lib64/libc.so.6 )') | libc_files(inner+'/fc45/usr/lib64', ARM, 'GROUP ( /usr/lib64/libc.so.6 )'))
    has(show(), ' /usr/lib64/Scrt1.o', ' /usr/lib64/libc.so.6', no=[' /usr/lib/lib'])
    has(show('--arch=aarch64'), f' /{inner}/fc45/usr/lib64/libc.so.6', '/usr/lib/gcc/aarch64-linux-gnu/16/', no=['fc44'])


@case
def layout_others(t):
    # Alpine: musl without being asked.
    show = in_root(t, 'alpine', libc_files('usr/lib', musl=True) | gcc_files('usr/lib/gcc/x86_64-alpine-linux-musl/15.2.0') | {'usr/lib/libgcc_s.so': 'GROUP ( libgcc_s.so.1 -lgcc )', 'usr/lib/libgcc_s.so.1': elf(X86)})
    for args in ((), ('--libc=musl',), ('--target=x86_64-linux-musl',)):
        has(show(*args), '--interp=/lib/ld-musl-x86_64.so.1', '--needed-name=libc.so /usr/lib/libc.so', 'libgcc_s.so.1 /usr/lib/gcc/x86_64-alpine-linux-musl/15.2.0/libgcc.a')
    # openSUSE: sys-root is the root, and not the usr in it.
    suse = 'usr/aarch64-suse-linux/sys-root/usr/lib64'
    show = in_root(t, 'suse', libc_files('usr/lib64') | libc_files(suse, ARM, 'GROUP ( /usr/lib64/libc.so.6 )') | gcc_files('usr/lib64/gcc/aarch64-suse-linux/16', ARM))
    has(show('--arch=aarch64'), f' /{suse}/libc.so.6', '/usr/lib64/gcc/aarch64-suse-linux/16/crtendS.o')
    # FreeBSD: GCC's files are with the C library, and never those of a Linux.
    script = 'GROUP ( /lib/libc.so.7 /usr/lib/libc_nonshared.a )'
    base = libc_files('usr/lib', script=script, freebsd=True) | gcc_files('usr/lib') | {'lib/libc.so.7': elf(X86, 9), 'usr/lib/libc_nonshared.a': archive(), 'usr/lib/libm.so': Path('../../lib/libm.so.5'), 'lib/libm.so.5': elf(X86, 9)}
    linux = libc_files('usr/lib64') | gcc_files('usr/lib/gcc/x86_64-pc-linux-gnu/16') | {'usr/lib64/libz.so': elf(X86, 3)}
    show = in_root(t, 'linux', linux | {f'srv/{k}': v for k, v in base.items()} | {f'bare/{k}': v for k, v in base.items() if 'gcc' not in k})
    for args in ((), ('--libc=freebsd',), ('--target=x86_64-unknown-freebsd15.2',)):
        has(show('--sysroot=/srv', '-lm', *args), '--target=x86_64-freebsd', '--interp=/libexec/ld-elf.so.1', ' /srv/usr/lib/crtbeginS.o', ' /srv/lib/libc.so.7', ' /srv/usr/lib/libm.so', no=['linux-gnu', 'x86_64-linux'])
    has(show('--sysroot=/bare'), ' /bare/usr/lib/crti.o', no=['crtbegin', 'libgcc'])
    has(show('--sysroot=/srv', '-L/usr/lib64', '-lz'), 'no library for -lz', 'for another machine: /usr/lib64/libz.so')
    has(show('--sysroot=/srv', '--libc=glibc'), 'x86_64 with glibc in /srv')
    has(show('--libc=freebsd'), 'x86_64 with freebsd in /:')


@case
def layout_android(t):
    """The NDK: start files for each version, static libraries for all of them, and clang's own files beside the sysroot."""
    e, lib = elf(ARM), 'ndk/sysroot/usr/lib'
    def version(machine, n, kind=ARM):
        return {f'{lib}/{machine}-linux-android/{n}/{f}': elf(kind) for f in ('crtbegin_dynamic.o', 'crtbegin_static.o', 'crtend_android.o', 'libc.so', 'libdl.so', 'libm.so')}
    clang = 'ndk/lib/clang/21/lib/linux'
    show = in_root(t, 'android', libc_files('usr/lib') | gcc_files('usr/lib/gcc/x86_64-pc-linux-gnu/16') | version('aarch64', 29) | version('aarch64', 35) | version('x86_64', 35, X86)
                   | {f'{lib}/aarch64-linux-android/{n}': archive(('a.o/', e)) for n in ('libc.a', 'libm.a')} | {'ndk/lib/clang/9/lib/linux/libclang_rt.builtins-aarch64-android.a': archive(('a.o/', e))}
                   | {f'{clang}/{n}': archive(('a.o/', e)) for n in ('libclang_rt.builtins-aarch64-android.a', 'aarch64/libunwind.a')})
    ndk, at = '--sysroot=/ndk/sysroot', f'/{lib}/aarch64-linux-android'
    rt = f' /{clang}/libclang_rt.builtins-aarch64-android.a /{clang}/aarch64/libunwind.a'
    for args in (('--arch=aarch64', '--libc=android35'), ('--target=aarch64-linux-android35',), ('--target=aarch64-none-linux-android35',)):
        has(show(ndk, *args, '-lm'), f'--target=aarch64-android --emit=exe --interp=/system/bin/linker64 {at}/35/crtbegin_dynamic.o --needed-name=libm.so {at}/35/libm.so x.o -o x{rt} '
            f'--needed-name=libdl.so {at}/35/libdl.so --needed-name=libc.so {at}/35/libc.so{rt} {at}/35/crtend_android.o\n', no=['gcc', 'crti', '/9/'])
    has(show(ndk, '--target=aarch64-linux-android29', '-static', '-lm'), f'--emit=static-exe {at}/29/crtbegin_static.o {at}/libm.a x.o -o x --start-group{rt} {at}/libc.a --end-group {at}/29/crtend_android.o')
    has(show(ndk, '--target=aarch64-linux-android35', f'--gcc-dir=/{clang}', '-lgcc'), f'/35/crtbegin_dynamic.o{rt.split()[0]:>{len(rt.split()[0])+1}} x.o')
    # The version is part of what is asked for, and the machine is not guessed among those of the NDK.
    has(show(ndk, '--target=aarch64-linux-android34'), 'aarch64 with android34', 'the versions android29 android35')
    has(show(ndk, '--arch=aarch64'), 'the versions android29 android35 (--libc says which)')
    has(show(ndk, '--libc=android35'), 'for x86_64 and for aarch64: --arch')
    has(show(ndk, '--arch=aarch64', '--libc=android'), 'the version of Android (API)')
    has(show(ndk, '--target=aarch64-linux-android35', '--libc=android34'), 'the version of Android is already 35')
    has(show('--libc=android35'), 'x86_64 with android35 in /')


@case
def layout_sysroot(t):
    """The root of another system, whose links and scripts name files by the paths they have there."""
    host = libc_files('usr/lib') | gcc_files('usr/lib/gcc/x86_64-pc-linux-gnu/16') | {'usr/lib/libz.so.1': elf(X86), 'usr/lib/libstdc++.so': elf(X86), 'usr/lib/libw.so': elf(X86)}
    other = libc_files('usr/lib') | {'lib': Path('/usr/lib'), 'usr/lib/libz.so': Path('/usr/lib/libz.so.1'), 'usr/lib/libz.so.1': elf(X86), 'usr/lib/libup.so': Path('../../../../usr/lib/libz.so.1'),
                                     'usr/lib/libw.so': Path('/usr/lib/libw.so.2'), 'usr/lib/libround.so': Path('libround.so')}
    board = libc_files('usr/lib/aarch64-linux-gnu', ARM) | gcc_files('usr/lib/gcc/aarch64-linux-gnu/12', ARM)
    show = in_root(t, 'host', host | {f'srv/{k}': v for k, v in other.items()} | {f'board/{k}': v for k, v in board.items()} | {f'plain/{k}': v for k, v in libc_files('lib', musl=True).items() if 'libc.so' not in k})
    has(show('--sysroot=/srv/', '-lz', '-lup'), '--needed-name=libz.so /srv/usr/lib/libz.so.1', '--needed-name=libup.so /srv/usr/lib/libz.so.1', ' /srv/usr/lib/Scrt1.o', no=[' /usr/lib/lib', ' /usr/lib/S'])
    has(show('--sysroot=/srv', '-lw'), 'no library for -lw')
    has(show('--sysroot=/srv', '-lround'), 'no library for -lround')
    # The machine is that of the start files there.
    has(show('--sysroot=/board'), '--target=aarch64-linux', ' /board/usr/lib/aarch64-linux-gnu/libc.so.6', ' /board/usr/lib/gcc/aarch64-linux-gnu/12/crtbeginS.o')
    has(show('--sysroot=/board', '--arch=x86_64'), 'no start files', 'x86_64 in /board')
    has(show('--sysroot=/none'), 'no start files', '/none')
    # A directory that does not show whose C library it has needs to be told.
    has(show('--sysroot=/plain', '-static'), 'no start files')
    has(show('--sysroot=/plain', '-static', '--libc=musl'), ' /plain/lib/libc.a')


@case
def targets_refused(t):
    for name in ('wasm32', 'aarch64-none-elf', 'aarch64-linux-gnu_ilp32', 'x86_64-freebsdish', 'linux'):
        t.fails('no target of a program', args=[f'--target={name}', 'x.o'])
    t.run(t.scarpc, '--target=x86_64-freebsd', '--emit=static-exe', '--builtin-start', HERE/'nolibc.scarp', '-o', 'x', status=2)


@case
def musl_target(t):
    """Another C library for this machine: its files, its dynamic linker, and no libgcc_s of glibc's."""
    if not Path('/usr/lib/musl/lib/Scrt1.o').is_file():
        raise Skip('musl')
    main = ROOT/'tests/run/tuple_let.scarp'
    for mode in ((), ('-static',)):
        t.driver('--target=x86_64-linux-musl', *mode, main, '-lm', '-o', 'program')
        assert result(t, t.work/'program') == (0, (ROOT/'tests/run/tuple_let.out').read_bytes(), b'')
        assert re.findall(r'\(NEEDED\).*\[(.*)\]', well_formed(t, t.work/'program')) == ([] if mode else ['libc.so'])


# ---- what FreeBSD's files have and glibc's do not

@case
def default_version_in_archive(t):
    """An archive defines name@@VERSION for what asks for name."""
    a = t.cc('v.c', text='int new_one(void){return 6;} int old_one(void){return 5;}\n__asm__(".symver new_one,one@@V2\\n.symver old_one,one@V1");')
    t.run('ar', 'rcs', 'libv.a', a)
    t.driver('-static', t.cc('m.c', text='int one(void); int main(void){return one();}'), '-L.', '-lv', '-o', 'x')
    t.run(t.work/'x', status=6)


@case
def old_constructors(t):
    """.ctors is linked when the start files run it, and refused when nothing would."""
    text = '#include <stdio.h>\nstatic void f(void){puts("early");}\nstatic void (*const p)(void) __attribute__((section("%s"),used))=f;\nint main(void){puts("main");return 0;}'
    user = t.cc('user.c', '-fPIC', text=text % '.ctors,\\"aw\\"#')
    t.fails('constructors in a section that is not linked', args=[user])
    begin = t.cc('begin.c', '-fPIC', text='typedef void (*F)(void); static F s[1] __attribute__((section(".ctors,\\"aw\\"#"),used))={(F)-1};')
    end = t.cc('end.c', '-fPIC', text='typedef void (*F)(void); static F e[1] __attribute__((section(".ctors,\\"aw\\"#"),used))={0};\n__attribute__((constructor)) static void all(void){ F *volatile p=e; for(p--; *p!=(F)-1; p--) (*p)(); }')
    t.driver(begin, user, end, '-o', 'x')
    assert result(t, t.work/'x') == (0, b'early\nmain\n', b'')
    t.fails('.ctors.5', args=[begin, t.cc('five.c', '-fPIC', text=text % '.ctors.5,\\"aw\\"#'), end])


@case
def status_of_scarpc(t):
    """A program that does not compile: scarpc's own diagnostics and status."""
    (t.work/'bad.scarp').write_text('unit bad\n\nF main() -> i32 export "main":\n\tret nothing\n')
    a = t.run(t.scarpc, 'bad.scarp', '-o', 'x.o', status=None)
    b = t.driver('bad.scarp', '-o', 'x', status=None)
    assert a.returncode == b.returncode != 0 and a.stderr == b.stderr, (a, b)
    assert not (t.work/'x').exists()


@case
def roles(t):
    """The driver uses base only, and scarpc opens only the files it is given."""
    text = (ROOT/'scarpc/driver.scarp').read_text()
    assert set(re.findall(r'^(?:use|mod) (\w+)', text, re.M)) == {'base'}
    need('strace')
    o = t.cc('main.c', text='#include <stdio.h>\nint main(void){puts("x");return 0;}')
    line = t.driver('--dry-run', o, '-lm', '-o', t.work/'x').stdout.decode().split()
    t.run('strace', '-f', '-e', 'trace=open,openat', '-o', 'trace', *line)
    opened = set(re.findall(r'open(?:at)?\((?:AT_FDCWD, )?"([^"]+)"', (t.work/'trace').read_text()))
    given = {w for w in line if w.startswith('/')}
    for path in opened-given:
        assert path.startswith((str(t.work)+'/', '/etc/ld.so', '/proc/', '/sys/', '/dev/')) or re.match(r'(/usr)?/lib(64)?/lib[cm]\.so\.6$', path), path


# ---- what is refused

@case
def symbols_refused(t):
    a = t.cc('a.c', text='int gone(void), lost(void); int two(void){return 1;} int main(void){ return gone()+lost(); }')
    b = t.cc('b.c', text='int two(void){return 2;}')
    text = t.fails('undefined symbol gone', 'undefined symbol lost', 'a.o', args=[a])
    t.fails('two', 'a.o', 'b.o', args=[a, b])
    t.fails('undefined symbol main', args=[b])
    (t.work/'main.scarp').write_text('unit main\n\nF gone() extern "gone_c"\n\nF main() -> i32 export "main":\n\tgone()\n\tret 0\n')
    t.fails('undefined symbol gone_c', args=[t.work/'main.scarp'])
    assert text.count('undefined symbol') == 2, text


@case
def inputs_refused(t):
    main = t.cc('main.c', text='int main(void){return 0;}')
    t.fails('-fPIE', args=[t.cc('fixed.c', '-fno-pie', text='int v; int *f(void){ return &v; } int main(void){return f()==0;}')])
    t.fails('link-time', args=[t.cc('lto.c', '-flto', text='int k;'), main])
    if t.run('cc', '-m32', '-c', 'main.c', '-o', 'm32.o', status=None).returncode == 0:
        t.fails('m32.o', args=[t.work/'m32.o'])
    (t.work/'text.o').write_text('not an object')
    t.fails('text.o', args=[main, t.work/'text.o'])
    t.fails('absent.o', args=[main, t.work/'absent.o'])
    p = t.run(t.scarpc, '--target', 'wasm32', '--emit=static-exe', HERE/'nolibc.scarp', '-o', 'wasm', status=None)
    assert p.returncode != 0 and b'NoExecutable' in p.stderr and not (t.work/'wasm').exists(), p
    for args in (['--emit=obj', main], ['--emit=odd', main], ['--emit=exe', main], ['--emit=static-exe', '--interp', '/x', main],
                 ['--emit=static-exe', '--start-group', main], ['--emit=static-exe', '--end-group', main],
                 ['--emit=exe', '--interp', '/x', '-S', HERE/'nolibc.scarp'], ['--rpath', '/x', HERE/'nolibc.scarp'],
                 ['--emit=static-exe', '--builtin-start', '/usr/lib/libc.so.6', main]):
        p = t.run(t.scarpc, *args, '-o', 'never', status=2)
        assert p.stderr and not (t.work/'never').exists(), args
    before = main.read_bytes()
    t.driver(main, '-o', main, status=2)
    assert main.read_bytes() == before


@case
def broken_inputs(t):
    """Objects, archives and libraries cut short or with bytes changed: a diagnostic or a program, never a crash."""
    a = t.cc('a.c', '-g', text='extern int d; int f(int); static __thread int k; int main(void){ return f(d)+k; }')
    b = t.cc('b.c', text='int d=1; int f(int x){ return x; }')
    t.run('ar', 'rcs', 'libb.a', b)
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libb.so', data=b'int d=1; int f(int x){ return x; }')
    line = t.driver('--dry-run', a, 'b.input', '-o', 'x').stdout.decode().split()
    failed = 0
    seed = 12345
    for source, others in ((a, 'libb.a'), (t.work/'libb.a', None), (t.work/'libb.so', None)):
        data = source.read_bytes()
        for i in range(130):
            changed = bytearray(data)
            seed = (seed*1103515245+12345) % 2**31
            if i % 3 == 0:
                changed = changed[:seed % len(data)]
            else:
                for _ in range(1+i % 4):
                    seed = (seed*1103515245+12345) % 2**31
                    # The headers and tables are where a change does most.
                    span = 64 if i % 3 == 1 else len(data)
                    changed[(seed >> 8) % span] = (seed >> 3) & 255
            broken = t.work/'broken'
            broken.write_bytes(changed)
            inputs = [str(broken), others] if others else [str(a), str(broken)]
            command = [w for w in line if w not in (str(a), 'b.input')]
            at = next(k for k, w in enumerate(command) if w.endswith('crtbeginS.o') or w.endswith('crti.o'))+1
            p = t.run(*command[:at], *inputs, *command[at:], status=None)
            assert p.returncode in (0, 2), (source.name, i, p.returncode, p.stderr[-300:])
            failed += p.returncode != 0
            if p.returncode:
                assert p.stderr, (source.name, i)
                assert not (t.work/'x').exists()
            (t.work/'x').unlink(missing_ok=True)
    assert failed > 100, failed


# ---- the tools around, and the same bytes every time

@case
def names_for_tools(t):
    main = t.work/'main.scarp'
    main.write_text('unit main\n\nF broken_here(p: *i32) -> i32:\n\tret *p\n\nF main() -> i32 export "main":\n\tret broken_here(null)\n')
    t.driver(main, '-o', 'program')
    runner = t.scarpc.parent/'scarp-run'
    if runner.is_file():
        p = t.run(runner, '--entry', main, './program', status=None)
        for core in re.findall(rb'/tmp/scarp-run-\d+\.core', p.stdout+p.stderr):
            Path(core.decode()).unlink(missing_ok=True)
        assert b'broken_here' in p.stdout+p.stderr, p
    need('gdb')
    o = t.cc('trap.c', '-g', '-O0', text='int deep(int x){ __builtin_trap(); return x; }\nint main(void){ return deep(4); }')
    t.driver(o, '-o', 'c_program')
    text = t.run('gdb', '-nx', '-batch', '-ex', 'run', '-ex', 'bt', './program').stdout.decode()
    assert 'broken_here' in text, text
    text = t.run('gdb', '-nx', '-batch', '-ex', 'run', '-ex', 'bt', './c_program').stdout.decode()
    assert 'deep (x=4)' in text and 'trap.c:1' in text, text


@case
def same_bytes(t):
    main = ROOT/'scarpc/driver.scarp'
    cache = t.work/'cache'
    outputs = set()
    for i, options in enumerate((['--jobs=1', '--no-cache'], ['--jobs=16', '--no-cache'], ['--jobs=16', '--no-cache', '--schedule-seed=7'],
                                 ['--cache-dir', cache], ['--cache-dir', cache], ['--check-leaks', '--no-cache'], ['--verify-debug', '--no-cache'])):
        t.driver(main, *options, '-o', f'p{i}')
        outputs.add((t.work/f'p{i}').read_bytes())
    assert len(outputs) == 1


@case
def link_map(t):
    o = t.cc('one.c', text='int one(void){return 1;}')
    t.run('ar', 'rcs', 'libone.a', o)
    main = t.cc('main.c', text='int one(void); int main(void){return one();}')
    t.driver(main, '-L.', '-lone', '--link-map=map', '-o', 'x')
    text = (t.work/'map').read_text()
    assert re.search(r'^[0-9a-f]{16} [0-9a-f]+ one \./libone\.a\(one\.o\)', text, re.M) and 'needs libc.so.6' in text, text


# ---- found in a review

@case
def driver_modes(t):
    """A linker script inside a group of the user's, and after --as-needed."""
    (t.work/'libscript.so').write_text('GROUP ( libreal.so AS_NEEDED ( libreal.so ) )')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libreal.so', data=b'int real(void){return 4;}')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libunused.so', data=b'int unused(void){return 4;}')
    main = t.cc('main.c', text='int real(void); int main(void){return real();}')
    t.driver(main, '-L.', '--rpath', t.work, '--start-group', '-lscript', '-lm', '--end-group', '-o', 'a')
    t.run('./a', status=4)
    t.driver(main, '-L.', '--rpath', t.work, '--as-needed', '-lscript', '-lunused', '-o', 'b')
    assert 'libunused' not in well_formed(t, t.work/'b')


@case
def outputs_kept_apart(t):
    source = t.work/'main.scarp'
    source.write_text('unit main\n\nF main() -> i32 export "main":\n\tret 0\n')
    o = t.cc('extra.c', text='int extra;')
    before = source.read_bytes(), o.read_bytes()
    for option in ('--link-map', '--trace'):
        for victim in (source, o, 'p'):
            t.driver(source, o, f'{option}={victim}', '-o', 'p', status=2)
    t.driver(o, source, '--link-map=m', '--trace=m', '-o', 'p', status=2)
    assert before == (source.read_bytes(), o.read_bytes()) and not (t.work/'p').exists()


@case
def tls_module_base(t):
    """One descriptor for several thread-local variables of a file; and a thread-local section with a name of its own."""
    o = t.cc('a.c', '-O2', '-fPIC', '-mtls-dialect=gnu2', text='''#include <stdio.h>
static __thread int a=7, z; __thread int k __attribute__((section(".mytls"))) = 9; int f(void){ return ++a + ++z; }
int main(void){ int v=f(); printf("%d %d %d\\n", v, f(), k); return 0; }''')
    assert b'_TLS_MODULE_BASE_' in t.run('nm', o).stdout
    same(t, [o])
    static_libc()
    static(t, [o])


@case
def main_in_archive(t):
    o = t.cc('main.c', '-fno-stack-protector', text='int main(void){return 6;}')
    t.run('ar', 'rcs', 'libapp.a', o)
    t.driver('--libc=none', 'libapp.a', '-o', 'p')
    t.run('./p', status=6)
    # Inputs that begin by themselves need no main.
    own = t.cc('own.c', '-O2', '-fno-stack-protector', text='''long scarp_syscall(long,long,long,long,long,long,long);
void _start(void){ scarp_syscall(231,8,0,0,0,0,0); }''')
    t.driver('--libc=none', own, '-o', 'q')
    t.run('./q', status=8)


@case
def names_of_the_linker(t):
    """_end is the program's though a library has one too."""
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libe.so', data=b'int e; char _end_[1]; int __bss_start_; __asm__(".globl _end\\n.set _end, _end_\\n"); int f(void){return e;}')
    main = t.cc('main.c', text='extern char _end[], __executable_start[]; int f(void); static int b; int main(void){ return f() || !((char*)&b >= __executable_start && (char*)&b < _end && _end - __executable_start < 100000); }')
    t.driver(main, '-L.', '-le', '--rpath', t.work, '-o', 'p')
    t.run('./p')


@case
def executable_stack(t):
    o = t.cc('nested.c', '-O0', text='int call(int(*f)(void)){return f();} int main(int c,char**v){ int g(void){return c;} return call(g); }')
    t.fails('a stack that can be run', args=[o])


@case
def versions_and_copies(t):
    """A copy asked for by a versioned name, and libraries whose only table is the old DT_HASH."""
    main = t.cc('main.c', '-fPIE', '-O1', text='''#include <stdlib.h>
#include <stdio.h>
extern char **env; __asm__(".symver env, environ@GLIBC_2.2.5");
int main(void){ char **p; __asm__("lea env(%%rip), %0":"=r"(p)); __asm__("mov env(%%rip), %0":"=r"(p)); clearenv();
 __asm__("mov env(%%rip), %0":"=r"(p)); setenv("A","b",1); __asm__("mov env(%%rip), %0":"=r"(p)); return p && p[0] ? p[0][2]==98 ? 3 : 1 : 2; }''')
    t.driver(main, '-o', 'p')
    t.run('./p', status=3)
    (t.work/'v.map').write_text('V1 { global: f; one; two; same; local: *; }; V2 { global: f; } V1;')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libold.so', '-Wl,--hash-style=sysv,--version-script=v.map', data=b'''
int f2(void){return 20;} int f1(void){return 10;} __asm__(".symver f2, f@@V2"); __asm__(".symver f1, f@V1");
int one=5; extern int two __attribute__((alias("one"))); int same(void){ return one==two && two==6; }''')
    user = t.cc('user.c', '-fPIE', text='int f(void), same(void); extern int one; int main(void){ __asm__("addl $1, one(%rip)"); return f()+same(); }')
    t.driver(user, '-L.', '-lold', '--rpath', t.work, '-o', 'q')
    t.run('./q', status=21)
    (t.work/'w.map').write_text('W1 { global: only; get; };')
    t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', 'libw.so', '-Wl,--version-script=w.map', data=b'int only=5; int get(void){return only;}')
    user = t.cc('w.c', '-fPIE', text='int get(void); __asm__(".symver mine, only@W1"); int main(void){ __asm__("movl $9, mine(%rip)"); return get(); }')
    t.driver(user, '-L.', '-lw', '--rpath', t.work, '-o', 'r')
    t.run('./r', status=9)


@case
def old_versions(t):
    """Names in two versions: the default one without a version, the other when it is asked for."""
    names = [f'f{i}' for i in range(12)]
    (t.work/'v.map').write_text(f'V1 {{ global: {"; ".join(names)}; local: *; }}; V2 {{ global: {"; ".join(names)}; }} V1;')
    # The old and the default version of a name stand in either order in the library's table.
    both = [f'int {n}_1(void){{return 1;}} __asm__(".symver {n}_1, {n}@V1");' for n in names]
    default = [f'int {n}_2(void){{return 2;}} __asm__(".symver {n}_2, {n}@@V2");' for n in names]
    lines = [x for i, (a, b) in enumerate(zip(both, default)) for x in ((a, b) if i % 2 else (b, a))]
    plain = ''.join(f'int {n}(void);' for n in names) + 'int main(void){ return ' + '+'.join(f'{n}()' for n in names) + '; }'
    asked = ''.join(f'int {n}_old(void); __asm__(".symver {n}_old, {n}@V1");' for n in names) + 'int main(void){ return ' + '+'.join(f'{n}_old()' for n in names) + '; }'
    plain, asked = t.cc('plain.c', '-fPIE', text=plain), t.cc('asked.c', '-fPIE', text=asked)
    for style in ('sysv', 'gnu'):
        t.run('cc', '-shared', '-fPIC', '-x', 'c', '-', '-o', f'lib{style}.so', f'-Wl,--hash-style={style},--version-script=v.map', data='\n'.join(lines).encode())
        t.driver(plain, '-L.', f'-l{style}', '--rpath', t.work, '-o', 'p')
        t.run('./p', status=24)
        t.driver(asked, '-L.', f'-l{style}', '--rpath', t.work, '-o', 'q')
        t.run('./q', status=12)


@case
def copy_of_old_version(t):
    """The copy of data in a version that is not the default is the one the library itself uses."""
    (t.work/'w.map').write_text('W1 { global: only; get; local: *; }; W2 { global: only; } W1;')
    data = t.cc('data.c', '-fPIC', text='int a=5, b=6; __asm__(".symver a, only@W1"); __asm__(".symver b, only@@W2");')
    code = t.cc('code.c', '-fPIC', text='extern int a; __asm__(".symver a, only@W1"); int get(void){return a;}')
    t.run('cc', '-shared', data, code, '-o', 'libw.so', '-Wl,--version-script=w.map')
    user = t.cc('w.c', '-fPIE', text='int get(void); __asm__(".symver mine, only@W1"); int main(void){ __asm__("movl $9, mine(%rip)"); return get(); }')
    t.driver(user, '-L.', '-lw', '--rpath', t.work, '-o', 'r')
    t.run('./r', status=9)


SCOPE = ROOT/'docs/implementation_note/linker-scope.md'
# The options of scarpc that are of the compile (docs/user_guide/building.md), not of the link.
COMPILE_OPTIONS = set('''-S -o --diagnostic-format=plain --diagnostic-format=json --target --features --trace --task-log
    --cache-dir --stats --verify-debug --fill-uninit --no-cache --verify-cache --jobs --schedule-seed'''.split())
# Options of GNU ld that scarpc does not have, however its source would look for them.
LD_OPTIONS = '''-T -r -s -S -x -X -e -u -z -h -i -n -N -q -E -Map -shared -static -pie -no-pie -relocatable -soname -rpath-link -init -fini
    -l -L -Bstatic -Bdynamic -Bsymbolic -O2 --script --gc-sections --no-gc-sections --print-gc-sections --icf=all --wrap --defsym --version-script
    --dynamic-list --undefined --require-defined --entry --strip-all --strip-debug --build-id --hash-style=gnu --eh-frame-hdr
    --no-undefined --allow-shlib-undefined --allow-multiple-definition --unresolved-symbols=ignore-all --sort-section=name
    --section-start --emit-relocs --just-symbols --plugin --threads --sysroot --dynamic-linker --library --library-path
    --exclude-libs --copy-dt-needed-entries --push-state --pop-state --image-base --relax --no-relax --trace-symbol --cref'''.split()
# The commands of GNU ld's scripts, and words that are none.
SCRIPT_WORDS = '''ENTRY INCLUDE INPUT GROUP AS_NEEDED OUTPUT SEARCH_DIR STARTUP OUTPUT_FORMAT TARGET REGION_ALIAS ASSERT EXTERN
    FORCE_COMMON_ALLOCATION INHIBIT_COMMON_ALLOCATION FORCE_GROUP_ALLOCATION INSERT NOCROSSREFS NOCROSSREFS_TO OUTPUT_ARCH
    LD_FEATURE PROVIDE PROVIDE_HIDDEN HIDDEN SECTIONS MEMORY PHDRS VERSION MAP SYSLIB HLL FLOAT NOFLOAT CREATE_OBJECT_SYMBOLS'''.split()
SECTION_TYPES = dict(NULL=0, PROGBITS=1, SYMTAB=2, STRTAB=3, RELA=4, HASH=5, DYNAMIC=6, NOTE=7, NOBITS=8, REL=9, SHLIB=10, DYNSYM=11,
                     INIT_ARRAY=14, FINI_ARRAY=15, PREINIT_ARRAY=16, GROUP=17, SYMTAB_SHNDX=18, RELR=19, LLVM_ADDRSIG=0x6fff4c03,
                     GNU_ATTRIBUTES=0x6ffffff5, GNU_HASH=0x6ffffff6, GNU_VERDEF=0x6ffffffd, GNU_VERNEED=0x6ffffffe, GNU_VERSYM=0x6fffffff,
                     X86_64_UNWIND=0x70000001, AARCH64_ATTRIBUTES=0x70000003)


def in_scope(name, made):
    """What the compiler or the driver takes is what the scope of the linker lists, no more and no less."""
    lists = re.findall(rf'^```text {name}\n(.*?)^```', SCOPE.read_text(), re.S | re.M)
    if len(lists) != 1:
        raise AssertionError(f'{SCOPE.name} has {len(lists)} lists {name}')
    words = lists[0].split()
    more, less = sorted(set(made)-set(words)), sorted(set(words)-set(made))
    if more or less or len(words) != len(set(words)):
        raise AssertionError(f'{name}: taken but not in the list: {more}; in the list but not taken: {less}.\n'
                             f'The scope of the linker does not grow by itself: {SCOPE.name} says when it may, and who decides.')


def options_of(source):
    """The words that begin with a dash and that an argument is compared with."""
    text = (ROOT/source).read_text()
    return set(re.findall(r'str_eq\(arg, "(--?\w[^"]*)"', text)) | set(re.findall(r'value_of\(d, args, &i, "(-[^"]+)"', text))


def relocatable(machine, relocations=(), section=None):
    """An object of _start: with the relocations, by their numbers, 16 bytes apart, or with one more section of a type."""
    code = bytes(16*max(1, len(relocations)))
    names = b'\0_start\0other\0'
    symbols = bytes(24)+struct.pack('<IBBHQQ', 1, 0x12, 0, 1, 0, 16)+struct.pack('<IBBHQQ', 8, 0x12, 0, 1, 0, 16)
    relas = b''.join(struct.pack('<QQq', 16*i, 2 << 32 | kind, 0) for i, kind in enumerate(relocations))
    sections = [('', 0, 0, b'', 0, 0, 0), ('.text', 1, 6, code, 0, 0, 0), ('.symtab', 2, 0, symbols, 3, 1, 24), ('.strtab', 3, 0, names, 0, 0, 0),
                ('.rela.text', 4, 64, relas, 2, 1, 24)]
    if section is not None:
        sections.append(('extra', section, 2, bytes(16), 0, 0, 0))
    texts = b'\0'+b''.join(s[0].encode()+b'\0' for s in sections)+b'.shstrtab\0'
    sections.append(('.shstrtab', 3, 0, texts, 0, 0, 0))
    body, heads = b'', b''
    for name, kind, flags, data, link, info, entry in sections:
        where = texts.index(b'\0'+name.encode()+b'\0')+1 if name else 0
        heads += struct.pack('<IIQQQQIIQQ', where, kind, flags, 0, 64+len(body), len(data), link, info, 8 if kind else 0, entry)
        body += data+bytes(-len(data) % 8)
    return (b'\x7fELF\2\1\1'+bytes(9)+struct.pack('<HHIQQQIHHHHHH', 1, machine, 1, 0, 0, 64+len(body), 0, 64, 0, 0, 64, len(sections), len(sections)-1)
            + body+heads)


@case
def scope_options(t):
    options = options_of('scarpc/compiler.scarp')
    if not COMPILE_OPTIONS <= options:
        raise AssertionError(f'no longer options: {COMPILE_OPTIONS-options}')
    in_scope('scarpc-options', options-COMPILE_OPTIONS)
    (t.work/'a.o').write_bytes(relocatable(62))
    for option in LD_OPTIONS:
        if option not in COMPILE_OPTIONS and b'UnknownOption' not in t.run(t.scarpc, option, 'a.o', '--emit=static-exe', '-o', 'p', status=None).stderr:
            raise AssertionError(f'{option} is taken, but not in the scope of the linker ({SCOPE.name})')
    in_scope('driver-options', options_of('scarpc/driver.scarp')-{'--as-needed', '--no-as-needed', '--start-group', '--end-group', '--whole-archive'})


@case
def scope_script(t):
    words = set(SCRIPT_WORDS) | set(re.findall(r'str_eq\(word, "([A-Z_]+)"\)', (ROOT/'scarpc/driver.scarp').read_text()))
    (t.work/'a.o').write_bytes(relocatable(62))
    taken = set()
    for word in words:
        # AS_NEEDED is one of the words within INPUT.
        text = 'INPUT ( AS_NEEDED ( a.o ) )' if word == 'AS_NEEDED' else f'{word} ( a.o )'
        (t.work/'libs.so').write_text(text)
        if t.driver('--libc=none', '--arch=x86_64', '--dry-run', './libs.so', status=None).returncode == 0:
            taken.add(word)
    in_scope('script-commands', taken)


@case
def scope_sections(t):
    taken = set()
    for name, kind in SECTION_TYPES.items():
        (t.work/'a.o').write_bytes(relocatable(62, section=kind))
        p = t.run(t.scarpc, '--target=x86_64-linux', '--emit=static-exe', 'a.o', '-o', 'p', status=None)
        # The empty tables of these types may be broken; what counts is that the type is known.
        if b'of a type that is not linked' not in p.stderr and b'relocations without addends' not in p.stderr:
            taken.add(name)
    in_scope('section-types', taken)


@case
def scope_relocations(t):
    numbers = (ROOT/'scarpc/link/numbers.scarp').read_text()
    for machine, target, prefix in (62, 'x86_64-linux', 'R_X86_64'), (183, 'aarch64-linux', 'R_AARCH64'):
        names = {int(n): name for name, n in re.findall(rf'^pub C {prefix}_(\w+): isize = (\d+)$', numbers, re.M)}
        taken = set()
        for first in range(0, 1280, 40):
            kinds = range(first, first+40)
            (t.work/'a.o').write_bytes(relocatable(machine, kinds))
            p = t.run(t.scarpc, f'--target={target}', '--emit=exe', '--interp=/none', 'a.o', '-o', 'p', status=None)
            refused = set(map(int, re.findall(rb'a relocation that is not linked, number (\d+)', p.stderr)))
            if b'a.o' not in p.stderr or not refused <= set(kinds):
                raise AssertionError(p.stderr.decode())
            taken |= {names.get(k, str(k)) for k in kinds if k not in refused}
        in_scope(prefix, taken)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--driver', type=Path, default=ROOT/'out/scarp-driver')
    parser.add_argument('--case', action='append', default=[], help='only the cases whose names contain this')
    parser.add_argument('--times', action='store_true')
    args = parser.parse_args()
    cases = [(n, f) for n, f in CASES if not args.case or any(c in n for c in args.case)]
    (ROOT/'out').mkdir(exist_ok=True)
    failures, skipped = 0, []
    with tempfile.TemporaryDirectory(prefix='link-', dir=ROOT/'out') as td:
        tools = Tools(args.compiler.resolve(), args.driver.resolve(), Path(td))

        def one(item):
            name, f = item
            start = time.time()
            try:
                f(tools.at(name))
            except Skip as e:
                return name, 'skip', str(e), time.time()-start
            except Exception as e:
                return name, 'fail', f'{type(e).__name__}: {e}', time.time()-start
            return name, 'ok', '', time.time()-start
        with ThreadPoolExecutor(min(8, os.cpu_count() or 1)) as pool:
            for name, state, why, seconds in pool.map(one, cases):
                if args.times and seconds > 1:
                    print(f'{seconds:6.1f}s {name}')
                if state == 'fail':
                    failures += 1
                    print(f'FAIL {name}: {why}')
                elif state == 'skip':
                    skipped.append(f'{name} (no {why})')
    if skipped:
        print('skipped: '+', '.join(skipped))
    print(f'link: {len(cases)-failures-len(skipped)} of {len(cases)} cases passed')
    return bool(failures)


if __name__ == '__main__':
    raise SystemExit(main())
