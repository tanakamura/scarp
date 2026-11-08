#!/usr/bin/env python3
"""Minimal end-to-end regression tests for the SCARP JSON parser."""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
COMPILER = os.environ.get("SCARP", str(ROOT / "out/scarpc"))
ENTRY = str(ROOT / "examples/json/scarp/main.scarp")


def run(args, *, timeout=3, **kwargs):
    return subprocess.run(args, timeout=timeout, check=True, **kwargs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compiler", default=COMPILER)
    compiler = parser.parse_args().compiler
    with tempfile.TemporaryDirectory(prefix="json-scarp-") as temp:
        work = Path(temp)
        obj = work / "jsonfmt.o"
        exe = work / "jsonfmt"
        run([compiler, ENTRY, "-o", str(obj)])
        run([os.environ.get("CC", "cc"), "-no-pie", str(obj), "-o", str(exe)])

        cases = {
            "number": (b"1", b"1\n"),
            "string": (b'"x"', b'"x"\n'),
            "empty-string": (b'""', b'""\n'),
            "escaped-string": (b'"a\\nb"', b'"a\\nb"\n'),
            "trailing-space": (b"1 \t\n", b"1\n"),
        }
        for name, (source, expected) in cases.items():
            path = work / f"{name}.json"
            path.write_bytes(source)
            result = run([str(exe), str(path)], stdout=subprocess.PIPE, timeout=3)
            assert result.stdout == expected, (name, result.stdout, expected)
            run([str(exe), "--check", str(path)], stdout=subprocess.PIPE, timeout=3)

        print(f"SCARP JSON smoke: {len(cases)} minimal cases passed")


if __name__ == "__main__":
    main()
