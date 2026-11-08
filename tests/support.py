"""Shared command runner and compiler paths for repository integration tests."""
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]
BOOTSTRAP = ROOT / 'out/scarpc'


def program_entry(path):
    """The entry file of a program: the file, or a program directory's main.scarp (else lib.scarp)."""
    path = Path(path)
    if path.is_dir():
        return path/'main.scarp' if (path/'main.scarp').is_file() else path/'lib.scarp'
    return path


def run(*args, success=True, cwd=ROOT, env=None, data=None, timeout=120):
    result = subprocess.run(
        list(map(str, args)), cwd=cwd, env=env, input=data,
        capture_output=True, timeout=timeout,
    )
    if (result.returncode == 0) != success:
        raise AssertionError(
            f'{args}: exit {result.returncode} (success={success})\n'
            f'{result.stdout.decode(errors="replace")}\n'
            f'{result.stderr.decode(errors="replace")}'
        )
    return result
