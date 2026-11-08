#!/usr/bin/env python3
"""Nothing in the language limits nesting: a deep expression compiles and gives its value."""
import argparse
from pathlib import Path
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP

DEPTH = 400


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    (ROOT/'out').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='nesting-', dir=ROOT/'out') as td:
        work = Path(td)
        (work/'deep.scarp').write_text('unit deep\n\nF main() -> i32 export "main":\n\tret ' + '('*DEPTH + '7' + ')'*DEPTH + '\n')
        result = subprocess.run([compiler, work/'deep.scarp', '-o', work/'deep.o'], capture_output=True, text=True, timeout=60)
        assert result.returncode == 0, result
        subprocess.run(['cc', '-no-pie', work/'deep.o', '-o', work/'deep'], check=True)
        assert subprocess.run([work/'deep'], timeout=10).returncode == 7
    print(f'nesting: {DEPTH} parentheses compile and run')


if __name__ == '__main__':
    main()
