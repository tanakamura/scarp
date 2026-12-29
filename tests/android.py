#!/usr/bin/env python3
"""Programs for Android on aarch64, made here and run on a device that ssh reaches: the fixtures of tests/run, the conversions
of floats and the examples of the specification, C and C++ programs beside those of lld, all linked by scarp-driver, dynamic
and static; the assembly text of -S against the object; and scarpc on the device, which must make itself again, the same
bytes as here. Not a part of make test: it needs clang and lld (--target=aarch64-linux-android35) and
  the NDK's toolchains/llvm/prebuilt/<host> (--ndk), of which the sysroot and lib/clang are used, and
  a device with sshd (--ssh, a name for ssh without a password). Only a new directory there is written to, and removed.
Without --ssh the programs are linked and not run."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile

import float_conversion
import spec_examples
from support import ROOT

API = '35'
TARGET = f'aarch64-linux-android{API}'
MODES = {'dynamic': ([], ['-pie']), 'static': (['-static'], ['-static'])}
NATIVE = {'android': ['link/android.c'], 'exceptions': ['link/exceptions.cc', 'link/thrower.cc'],
          'standard_library': ['link/standard_library.cc'], 'tls_alignment': ['link/tls_alignment.c']}
ASM = [*(ROOT/'tests/run').glob('*.scarp'), *(ROOT/'examples/small').glob('*.scarp'), ROOT/'examples/aobench/main.scarp',
       ROOT/'scarpc/main.scarp', ROOT/'scarpc/driver.scarp']


def run(*args):
    p = subprocess.run(list(map(str, args)), capture_output=True, text=True, timeout=120)
    if p.returncode:
        raise AssertionError(f'{" ".join(map(str, args))}\n{(p.stderr+p.stdout)[-2000:]}')


class Build:
    """The programs go to out; script is what the device runs, a line for each."""
    def __init__(self, args, work):
        self.scarpc = args.compiler.resolve()
        self.sysroot = args.ndk.resolve()/'sysroot'
        self.resources = sorted((args.ndk.resolve()/'lib/clang').iterdir())[-1]
        self.driver = [args.driver.resolve(), '--scarpc', self.scarpc, f'--sysroot={self.sysroot}', f'--target={TARGET}']
        self.work, self.out = work, work/'t'
        self.out.mkdir()
        self.jobs, self.script, self.count = [], [], 0

    def clang(self, source):
        plus = ['-stdlib=libc++'] if source.suffix == '.cc' else []
        return ['clang++' if plus else 'clang', f'--target={TARGET}', f'--sysroot={self.sysroot}', '-w', *plus]

    def compile(self, source, name, *flags):
        out = self.work/name
        run(*self.clang(source), *flags, '-c', source, '-o', out)
        return out

    def program(self, name, status, output):
        """The program name is to end with status ("trap": by the signal of one) and write output."""
        self.count += 1
        if output is not None:
            (self.out/f'{name}.want').write_bytes(output)
        self.script.append(f'one {name} {status}')

    def fixture(self, source, name, mode, companion, flags=()):
        inputs = [source, self.work/'runtime.o']
        if companion:
            inputs.append(self.compile(companion, f'{name}.o', *flags))
        run(*self.driver, *MODES[mode][0], *inputs, '-lm', '--no-cache', '-o', self.out/name)

    def native(self, name, mode):
        objects = [self.compile(ROOT/'tests'/source, f'{Path(source).stem}.{mode}.o', '-O1') for source in NATIVE[name]]
        libraries = ['-lc++_static', '-lc++abi', '-lm'] if NATIVE[name][0].endswith('.cc') else ['-lm']
        flags, reference = MODES[mode]
        run(*self.driver, *flags, *objects, *libraries, '-o', self.out/f'{name}.{mode}')
        run(*self.clang(ROOT/'tests'/NATIVE[name][0]), *reference, f'-resource-dir={self.resources}', '-fuse-ld=lld', '-nostdlib++', *objects,
            *libraries, '-o', self.out/f'{name}.{mode}.ref')

    def bare(self):
        """A program without a C library: its start, its arguments and its system calls."""
        source = self.work/'bare.scarp'
        source.write_text('''unit bare

F scarp_syscall(number: i64, a: i64, b: i64, c: i64, d: i64, e: i64, f: i64) -> i64 extern "scarp_syscall"

F main(count: i32, args: **u8, environment: **u8) -> i32 export "main":
	let text = "no C library\\n"
	let n = scarp_syscall(64, 1, cvt(i64, cvt(usize, text.data)), cvt(i64, text.len), 0, 0, 0)
	if *offset(args, cvt(isize, count)) != null || *environment == null:
		ret 1
	ret cvt(i32, n + count)
''')
        run(self.driver[0], '--scarpc', self.scarpc, '--arch=aarch64', '--libc=none', source, '--no-cache', '-o', self.out/'bare')

    def assembly(self, source, index):
        """The text of -S, assembled by clang, is the object: linked, for the object has fewer relocations left."""
        images = []
        text, obj = self.work/f'{index}.s', self.work/f'{index}.o'
        run(self.scarpc, '--target=aarch64-android', source, '-S', '-o', text, '--no-cache')
        run(self.scarpc, '--target=aarch64-android', source, '-o', obj, '--no-cache')
        run('clang', f'--target={TARGET}', '-c', text, '-o', self.work/f'{index}.2.o')
        for file in (obj, self.work/f'{index}.2.o'):
            linked = file.with_suffix('.exe')
            run('ld.lld', '-static', '--unresolved-symbols=ignore-all', '-e', '0', '--no-relax', file, '-o', linked)
            run('llvm-objcopy', '-O', 'binary', '-j', '.text', '-j', '.rodata', '-j', '.data', linked, linked.with_suffix('.bin'))
            images.append(linked.with_suffix('.bin').read_bytes())
        assert images[0] == images[1] and images[0], f'{source}: -S and the object differ'

    def itself(self):
        """What the device needs to make scarpc and scarp-driver, and what they are to be."""
        place = self.out/'self'
        inside = Path('sysroot/usr/lib/aarch64-linux-android')/API
        clang = Path('lib/clang')/self.resources.name/'lib/linux'
        for directory in (inside, clang/'aarch64'):
            (place/'ndk'/directory).mkdir(parents=True)
        for name in ('crtbegin_dynamic.o', 'crtend_android.o', 'libc.so', 'libm.so', 'libdl.so'):
            shutil.copyfile(self.sysroot.parent/inside/name, place/'ndk'/inside/name)
        for name in ('libclang_rt.builtins-aarch64-android.a', 'aarch64/libunwind.a'):
            shutil.copyfile(self.sysroot.parent/clang/name, place/'ndk'/clang/name)
        shutil.copytree(ROOT/'scarpc', place/'scarpc', ignore=lambda _, names: [n for n in names if n.startswith('.')])
        run(*self.driver, ROOT/'scarpc/main.scarp', '-lm', '--no-cache', '-o', place/'first')
        run(*self.driver, ROOT/'scarpc/driver.scarp', '--no-cache', '-o', place/'scarp-driver')
        run(self.scarpc, '--target=aarch64-android', ROOT/'scarpc/main.scarp', '--no-cache', '-o', place/'want.o')

    def add_all(self):
        run(self.scarpc, '--target=aarch64-android', ROOT/'runtime/scarp_rt.scarp', '--no-cache', '-o', self.work/'runtime.o')
        for source in sorted((ROOT/'tests/run').glob('*.scarp')):
            companion = source.with_suffix('.c') if source.with_suffix('.c').is_file() else None
            status = source.with_suffix('.exit')
            for mode in MODES:
                for level in (('-O0', '-O2') if companion else ('',)):
                    name = f'{source.stem}{level}.{mode}'
                    self.jobs.append((self.fixture, source, name, mode, companion, [level]))
                    self.program(name, status.read_text().strip() if status.exists() else 0, source.with_suffix('.out').read_bytes())
        entry, harness = self.work/'conversions.scarp', self.work/'conversions.c'
        texts = float_conversion.sources(exact=False)
        entry.write_text(texts[0]), harness.write_text(texts[1])
        for level in ('-O0', '-O2'):
            self.jobs.append((self.fixture, entry, f'conversions{level}', 'dynamic', harness, [level, '-ffp-model=strict']))
            self.program(f'conversions{level}', 0, b'')
        for name in NATIVE:
            for mode in MODES:
                self.jobs.append((self.native, name, mode))
                self.count += 1
                self.script.append(f'./{name}.{mode}.ref > {name}.{mode}.want 2>&1; one {name}.{mode} $?')
        for example in spec_examples.load_examples():
            expected = example['metadata'].get('Expect')
            if not example['fixture'] and expected in ('run', 'trap'):
                name = 'spec-'+example['id'].replace('/', '-')
                self.jobs.append((self.fixture, example['path'], name, 'dynamic', spec_examples.companion_path(example), ['-O2']))
                self.program(name, 0 if expected == 'run' else 'trap', None)
        self.jobs.append((self.bare,))
        self.program('bare', 14, b'no C library\n')
        for index, source in enumerate(ASM):
            self.jobs.append((self.assembly, source, index))
        self.jobs.append((self.itself,))


SCRIPT = r'''
ok=0
one() {
	./$1 > $1.got 2>&1 < /dev/null; status=$?
	[ "$2" = trap ] && [ $status = 132 ] && status=trap
	if [ "$status" = "$2" ] && { [ ! -f $1.want ] || cmp -s $1.got $1.want; }; then ok=$((ok+1)); return; fi
	echo "FAIL $1: status $status, expected $2"; [ -f $1.want ] && diff $1.got $1.want | head
}
'''
SELF = r'''
itself() {
	cd self; tools="--sysroot=ndk/sysroot --libc=android%s"
	cp first scarpc.bin; first=./scarpc.bin
	$first scarpc/main.scarp -o one.o --no-cache && cmp one.o want.o || return 1
	./scarp-driver --scarpc $first $tools scarpc/main.scarp -lm --no-cache -o second && cmp first second || return 1
	./scarp-driver --scarpc ./second $tools scarpc/driver.scarp --no-cache -o driver && cmp driver scarp-driver || return 1
	for jobs in 1 2 8; do ./second scarpc/main.scarp -o two.o --no-cache --jobs $jobs && cmp two.o want.o || return 1; done
	export XDG_CACHE_HOME=$PWD/cache
	for turn in 1 2; do ./second scarpc/main.scarp -o three.o && cmp three.o want.o || return 1; done
}
if (itself); then ok=$((ok+1)); else echo "FAIL scarpc on the device does not make itself"; fi
echo "RESULT $ok"
''' % API


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--compiler', type=Path, default=ROOT/'out/scarpc')
    parser.add_argument('--driver', type=Path, default=ROOT/'out/scarp-driver')
    parser.add_argument('--ndk', type=Path, required=True)
    parser.add_argument('--ssh')
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='android-', dir=ROOT/'out') as td:
        build = Build(args, Path(td))
        build.add_all()
        with ThreadPoolExecutor(min(8, os.cpu_count() or 1)) as pool:
            list(pool.map(lambda job: job[0](*job[1:]), build.jobs))
        count = build.count+1
        print(f'android: {count} programs linked, {len(ASM)} assembly texts the same as their objects')
        if not args.ssh:
            print('android: none run (no --ssh)')
            return 0
        (build.out/'run.sh').write_text(SCRIPT+'\n'.join(build.script)+SELF)
        pack = Path(td)/'t.tar'
        with tarfile.open(pack, 'w', format=tarfile.PAX_FORMAT) as t:
            t.add(build.out, arcname='t')
        with pack.open('rb') as data:
            p = subprocess.run(['ssh', '-T', '-o', 'BatchMode=yes', args.ssh, 'd=$(mktemp -d) && cd "$d" && tar xf - && cd t && sh run.sh; cd /; rm -rf "$d"'],
                               stdin=data, capture_output=True, text=True, timeout=300)
    print((p.stdout+p.stderr).strip()[-6000:])
    print(f'android: {count} programs')
    return int(f'RESULT {count}\n' not in p.stdout)


if __name__ == '__main__':
    raise SystemExit(main())
