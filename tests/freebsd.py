#!/usr/bin/env python3
"""Programs for FreeBSD: scarp-driver links the fixtures of tests/run and C and C++ programs, dynamic and static, with
the C library of a FreeBSD, and a virtual machine runs them beside those of clang and lld. Not a part of make test: it
needs clang, lld, qemu and two files of https://download.freebsd.org/releases/ :
  amd64/<release>/base.txz, unpacked (--sysroot), and
  CI-IMAGES/<release>/amd64/Latest/FreeBSD-<release>-amd64-BASIC-CI-ufs.raw.xz, unpacked (--image). It is not written to.
Without --image the programs are linked and not run."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import select
import subprocess
import tarfile
import tempfile
import time

from support import ROOT

MODES = {'dynamic': ([], ['-fPIE'], ['-pie']), 'static': (['-static'], [], ['-static'])}
C = {'freebsd': (['link/freebsd.c'], ['-lpthread', '-lm']),
     'exceptions': (['link/exceptions.cc', 'link/thrower.cc'], ['-lc++', '-lcxxrt', '-lm', '-lpthread']),
     'standard_library': (['link/standard_library.cc'], ['-lc++', '-lcxxrt', '-lm', '-lpthread'])}


def run(*args):
    p = subprocess.run(list(map(str, args)), capture_output=True, text=True, timeout=120)
    if p.returncode:
        raise AssertionError(f'{" ".join(map(str, args))}\n{(p.stderr+p.stdout)[-2000:]}')


def build(args, out):
    """Link every program into out, with what is to come of it, and the script that compares; returns their number."""
    driver = [args.driver.resolve(), '--scarpc', args.compiler.resolve(), f'--sysroot={args.sysroot.resolve()}']
    clang = lambda path: ['clang++' if path.suffix == '.cc' else 'clang', '--target=x86_64-unknown-freebsd', f'--sysroot={args.sysroot.resolve()}', '-w']
    script = ['cd "$(dirname "$0")"; export PROBE=1; ok=0',
              'one() { ./$1 > $1.got 2>&1; echo "status $?" >> $1.got; if cmp -s $1.got $2; then ok=$((ok+1)); else echo "FAIL $1"; diff $1.got $2 | head; fi; }']
    work = out.parent
    run('python3', ROOT/'runtime/build.py', '--compiler', args.compiler.resolve(), '--out', work/'runtime.o')
    jobs = []

    def fixture(source, name, mode):
        flags, compile_flags, _ = MODES[mode]
        inputs = [source, work/'runtime.o']
        if source.with_suffix('.c').is_file():
            inputs.append(work/f'{name}.o')
            run(*clang(source), *compile_flags, '-c', source.with_suffix('.c'), '-o', inputs[-1])
        run(*driver, *flags, *inputs, '-lm', '--no-cache', '-o', out/name)

    def native(name, mode):
        flags, compile_flags, link_flags = MODES[mode]
        sources, libraries = C[name]
        objects = []
        for source in sources:
            objects.append(work/f'{Path(source).stem}.{mode}.o')
            run(*clang(ROOT/'tests'/source), *compile_flags, '-O1', '-c', ROOT/'tests'/source, '-o', objects[-1])
        run(*driver, *flags, *objects, *libraries, '-o', out/f'{name}.{mode}')
        run(*clang(ROOT/'tests'/sources[0]), *link_flags, *objects, *libraries, '-fuse-ld=lld', '-o', out/f'{name}.{mode}.ref')

    for source in sorted((ROOT/'tests/run').glob('*.scarp')):
        status = source.with_suffix('.exit')
        (out/f'{source.stem}.want').write_bytes(source.with_suffix('.out').read_bytes()+f'status {status.read_text().strip() if status.exists() else 0}\n'.encode())
        for mode in MODES:
            jobs.append((fixture, source, f'{source.stem}.{mode}', mode))
            script.append(f'one {source.stem}.{mode} {source.stem}.want')
    for name in C:
        for mode in MODES:
            jobs.append((native, name, mode))
            program = f'{name}.{mode}'
            script.append(f'./{program}.ref > {program}.want 2>&1; echo "status $?" >> {program}.want; one {program} {program}.want')
    script.append('echo "RESULT $ok"')
    (out/'run.sh').write_text('\n'.join(script)+'\n')
    with ThreadPoolExecutor(min(8, os.cpu_count() or 1)) as pool:
        list(pool.map(lambda job: job[0](*job[1:]), jobs))
    return len(jobs)


def machine(image, disk):
    """Start the machine with disk, a tar file, as its second one; log in on the serial line and run the script."""
    p = subprocess.Popen(['qemu-system-x86_64', *(['-enable-kvm', '-cpu', 'host'] if os.access('/dev/kvm', os.W_OK) else []), '-m', '2048', '-smp', '4',
                          '-display', 'none', '-nic', 'none', '-monitor', 'none', '-serial', 'stdio', '-snapshot',
                          '-drive', f'file={image},format=raw,if=virtio', '-drive', f'file={disk},format=raw,if=virtio'],
                         stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    text = b''

    def until(word, seconds):
        nonlocal text
        end = time.time()+seconds
        while word not in text:
            if time.time() > end or p.poll() is not None:
                raise AssertionError(f'no {word!r} from the machine:\n{text[-2000:].decode(errors="replace")}')
            if select.select([p.stdout], [], [], 1)[0]:
                text += os.read(p.stdout.fileno(), 65536)
        before, text = text.split(word, 1)
        return before.decode(errors='replace').replace('\r', '')

    def say(line):
        p.stdin.write(line.encode()+b'\n')
        p.stdin.flush()
    try:
        until(b'login: ', 180)
        say('root')
        until(b'# ', 30)
        say('uname -sr; tar xf /dev/vtbd1 -C /tmp && sh /tmp/t/run.sh; echo FIN""ISHED')
        return until(b'FINISHED', 120).split('\n', 1)[1]
    finally:
        p.kill()
        p.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--compiler', type=Path, default=ROOT/'out/scarpc')
    parser.add_argument('--driver', type=Path, default=ROOT/'out/scarp-driver')
    parser.add_argument('--sysroot', type=Path, required=True)
    parser.add_argument('--image', type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='freebsd-', dir=ROOT/'out') as td:
        out = Path(td)/'t'
        out.mkdir()
        count = build(args, out)
        if not args.image:
            print(f'freebsd: {count} programs linked, none run (no --image)')
            return 0
        with tarfile.open(Path(td)/'t.tar', 'w', format=tarfile.USTAR_FORMAT) as t:
            t.add(out, arcname='t')
        text = machine(args.image.resolve(), Path(td)/'t.tar')
    print(text.strip())
    print(f'freebsd: {count} programs')
    return int(f'RESULT {count}\n' not in text)


if __name__ == '__main__':
    raise SystemExit(main())
