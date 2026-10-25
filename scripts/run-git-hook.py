"""Run local publication checks. This script never creates commits or pushes."""
from pathlib import Path
import re
import subprocess
import sys


def main():
    if len(sys.argv) < 2 or sys.argv[1] not in {'pre-commit', 'pre-push'}:
        raise RuntimeError('Expected a supported Git hook name')
    root = Path(subprocess.check_output(['git', 'rev-parse', '--show-toplevel'], text=True).strip())
    command = [sys.executable, str(root / 'scripts/check-public-source.py')]
    if sys.argv[1] == 'pre-commit':
        command.append('--staged')
    else:
        revisions = []
        for line in sys.stdin:
            fields = line.split()
            if len(fields) != 4 or not re.fullmatch(r'[0-9a-fA-F]{40}|[0-9a-fA-F]{64}', fields[1]):
                raise RuntimeError('Invalid Git update list (values redacted)')
            oid = fields[1]
            if set(oid) != {'0'} and oid not in revisions:
                revisions.append(oid)
        if not revisions:
            return 0  # Deleting remote refs sends no new object history.
        for revision in revisions:
            command.extend(['--revision', revision])
    return subprocess.run(command, cwd=root).returncode


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (RuntimeError, subprocess.CalledProcessError):
        print('Local publication check could not complete; push/commit blocked. Values redacted.', file=sys.stderr)
        sys.exit(2)
