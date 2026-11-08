#!/usr/bin/env python3
"""A source rewritten while scarpc builds: the build ends with SourceChanged (exit 2) and writes no object,
and the cache it fills gives, for the new text, the object of a build with --no-cache. The rewrite lands at
a point of a long one-thread build, found from a first build's time; a rewrite that misses the build (it
ended before, or read the new text) is tried again later or sooner. Only scarpc v1 (make scarpc-test)."""
import argparse
from pathlib import Path
import subprocess
import tempfile
import time

FUNCTIONS = 6000
ATTEMPTS = 8


def program(work):
    lines = ['unit changed', 'source part', 'F main() -> i32 export "main":', '\tret cvt(i32, f0(helper()) & 0)']
    for i in range(FUNCTIONS):
        call = f'\tret f{i + 1}(y)' if i + 1 < FUNCTIONS else '\tret y'
        lines += [f'F f{i}(x: u64) -> u64:', '\tlet y = x * 3 + 1', '\tif y > 100:', f'\t\tret y - {i}', call]
    (work/'main.scarp').write_text('\n'.join(lines) + '\n')


def part(work, value):
    (work/'part.scarp').write_text(f'unit\n\nF helper() -> u64:\n\tret {value}\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='source-changed-') as directory:
        work = Path(directory)
        program(work)
        cache = ['--cache-dir', str(work/'cache')]
        def build(output, *options):
            return [str(args.compiler), str(work/'main.scarp'), '-o', str(work/output), '--jobs', '1', *options]
        part(work, 1)
        start = time.monotonic()
        first = subprocess.run(build('out.o', '--no-cache'), capture_output=True)
        took = time.monotonic() - start
        assert first.returncode == 0, first.stderr.decode()
        delay, value = took / 2, 1
        for _ in range(ATTEMPTS):
            part(work, value)
            (work/'out.o').unlink(missing_ok=True)
            started = subprocess.Popen(build('out.o', *cache), stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            time.sleep(delay)
            ended = started.poll() is not None
            value += 1
            part(work, value)
            _, err = started.communicate(timeout=120)
            if started.returncode == 2 and b'SourceChanged' in err:
                assert not (work/'out.o').exists(), 'a build whose source changed wrote its object'
                break
            assert started.returncode == 0, err.decode()
            # The rewrite missed the build: it had ended, or the build read the new text.
            delay = delay / 2 if ended else delay * 1.5
        else:
            raise SystemExit(f'source changed: no rewrite in {ATTEMPTS} attempts was seen as SourceChanged')
        plain = subprocess.run(build('plain.o', '--no-cache'), capture_output=True)
        cached = subprocess.run(build('cached.o', *cache), capture_output=True)
        assert plain.returncode == 0 and cached.returncode == 0, (plain.stderr.decode(), cached.stderr.decode())
        assert (work/'plain.o').read_bytes() == (work/'cached.o').read_bytes(), 'the cache after SourceChanged gives another object'
    print('source changed: a source rewritten during the build ends it with SourceChanged, and the cache stays right')


if __name__ == '__main__':
    main()
