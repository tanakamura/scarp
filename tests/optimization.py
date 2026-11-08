#!/usr/bin/env python3
"""Generated code runs the benchmark kernels no slower than gcc -O1 (geometric mean <= 1, each <= 1.5x)."""
import argparse
import json
import math
from pathlib import Path
import re
import statistics
import subprocess
import tempfile
import time

from support import ROOT, BOOTSTRAP, program_entry

C_FLAGS = ('-std=c11', '-O1', '-ffp-contract=off', '-fno-builtin-sqrt')
GEOMEAN_LIMIT, EACH_LIMIT = 1.0, 1.5
ROUNDS = 5
# x86-64 baseline (SSE2) only, as gcc -O1 targets by default: no AVX (v-prefixed) or later extensions.
EXTENSIONS = set('''popcnt lzcnt tzcnt crc32 movbe andn bextr blsi blsmsk blsr bzhi pdep pext sarx shlx shrx rorx mulx
adcx adox pshufb palignr phaddd phaddw pmaddubsw pabsd pabsw psignd ptest pmulld pminsd pmaxsd pminud pmaxud pcmpeqq
pcmpgtq pblendvb blendvpd blendvps blendpd blendps roundsd roundss roundpd roundps dpps dppd insertps extractps pextrd
pinsrd pmovzxbd pmovsxbd haddpd haddps hsubpd addsubpd movddup lddqu fisttp'''.split())


def kernels(directory):
    """(name, SCARP entry, C source) for each NAME.scarp/NAME.c pair in DIRECTORY."""
    return [(p.stem, p, p.with_suffix('.c')) for p in sorted(Path(directory).glob('*.scarp')) if p.with_suffix('.c').is_file()]


def run(*args, cwd=ROOT, timeout=600):
    result = subprocess.run(list(map(str, args)), cwd=cwd, capture_output=True, timeout=timeout)
    assert result.returncode == 0, (args, result.returncode, result.stderr.decode(errors='replace')[-3000:])
    return result


def outputs(directory, stdout):
    """stdout plus the contents of every file the program wrote in its own directory (names may differ)."""
    return {'stdout': stdout, 'files': sorted(p.read_bytes() for p in directory.iterdir() if p.is_file())}


def timed(executable, directory):
    for stale in directory.iterdir():
        stale.unlink()
    start = time.perf_counter()
    result = run(executable, cwd=directory)
    return time.perf_counter() - start, outputs(directory, result.stdout)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    parser.add_argument('--kernels', type=Path, action='append',
                        help='directory of NAME.scarp/NAME.c pairs (default: tests/data/optimization and aobench)')
    parser.add_argument('--report', type=Path, help='write the measurements as JSON')
    parser.add_argument('--no-limit', action='store_true', help='measure and report without the speed limits')
    args = parser.parse_args()
    compiler = args.compiler.resolve()
    if args.kernels:
        programs = [k for directory in args.kernels for k in kernels(directory)]
    else:
        programs = [*kernels(ROOT/'tests/data/optimization'),
                    ('aobench', ROOT/'examples/aobench', ROOT/'tests/aobench_reference.c')]
    assert programs, 'no kernels'
    rows = []
    with tempfile.TemporaryDirectory(prefix='optimization-', dir=ROOT/'out') as td:
        work = Path(td)
        builds = []
        for name, scarp, c in programs:
            build = work/name
            build.mkdir()
            tick = time.perf_counter()
            run(compiler, program_entry(scarp), '-o', build/'kernel.o', '--no-cache')
            compile_s = time.perf_counter() - tick
            run('cc', '-no-pie', build/'kernel.o', '-lm', '-o', build/'scarp')
            run('cc', *C_FLAGS, '-no-pie', c, '-lm', '-o', build/'c')
            listing = run('objdump', '-d', '--no-show-raw-insn', '-M', 'intel', build/'kernel.o').stdout.decode()
            used = {m.group(1) for m in re.finditer(r'^\s+[0-9a-f]+:\t(?:rep \w+|(\w+))', listing, re.M) if m.group(1)}
            beyond = sorted(m for m in used if m in EXTENSIONS or (m.startswith('v') and m not in ('verr', 'verw')))
            assert not beyond, (name, 'instructions beyond x86-64 baseline (SSE2)', beyond)
            for side in ('scarp', 'c'):
                (build/(side+'-run')).mkdir()
            builds.append((name, build, compile_s))
        for name, build, compile_s in builds:
            times = {'scarp': [], 'c': []}
            # One untimed warm-up each, then alternate the order every round.
            seen = {side: timed(build/side, build/(side+'-run'))[1] for side in times}
            assert seen['scarp']['stdout'] == seen['c']['stdout'], (name, 'stdout differs from the C program',
                                                                    seen['scarp']['stdout'][:300], seen['c']['stdout'][:300])
            assert seen['scarp']['files'] == seen['c']['files'], (name, 'written files differ from the C program')
            for round_index in range(ROUNDS):
                for side in (('scarp', 'c') if round_index % 2 == 0 else ('c', 'scarp')):
                    elapsed, result = timed(build/side, build/(side+'-run'))
                    assert result == seen[side], (name, side, 'output changed between runs')
                    times[side].append(elapsed)
            scarp_s, c_s = statistics.median(times['scarp']), statistics.median(times['c'])
            rows.append({'kernel': name, 'scarp_s': scarp_s, 'c_s': c_s, 'ratio': scarp_s/c_s,
                         'compile_s': compile_s, 'times': times})
    geomean = math.exp(sum(math.log(r['ratio']) for r in rows) / len(rows))
    for r in rows:
        print(f"{r['kernel']:14s} SCARP {r['scarp_s']*1000:8.1f} ms  gcc -O1 {r['c_s']*1000:8.1f} ms  ratio {r['ratio']:5.2f}"
              f"  compile {r['compile_s']*1000:7.1f} ms")
    report = {'compiler': str(compiler), 'c_flags': C_FLAGS, 'rounds': ROUNDS, 'geomean_ratio': geomean, 'kernels': rows}
    if args.report:
        args.report.write_text(json.dumps(report, indent=2)+'\n')
    print(f'optimization: {len(rows)} kernels, geometric mean {geomean:.3f} of gcc -O1 '
          f'(limit {GEOMEAN_LIMIT}), worst {max(r["ratio"] for r in rows):.2f} (limit {EACH_LIMIT})')
    if not args.no_limit:
        slow = [(r['kernel'], round(r['ratio'], 2)) for r in rows if r['ratio'] > EACH_LIMIT]
        assert geomean <= GEOMEAN_LIMIT and not slow, (f'geometric mean {geomean:.3f}', 'over each-kernel limit', slow)


if __name__ == '__main__':
    main()
