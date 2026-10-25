"""Install reviewed hooks for this clone only, preserving existing custom hooks."""
from pathlib import Path
import subprocess
import sys


def main():
    root = Path(subprocess.check_output(['git', 'rev-parse', '--show-toplevel'], text=True).strip())
    target = root / 'scripts/git-hooks'
    for name in ('pre-commit', 'pre-push'):
        if not (target / name).is_file():
            raise RuntimeError('Required hook source is missing')
    existing = subprocess.run(['git', 'config', '--get', 'core.hooksPath'], cwd=root,
                              capture_output=True, text=True).stdout.strip()
    if existing and (root / existing).resolve() != target.resolve():
        raise RuntimeError('A custom hooksPath already exists. Keep it and chain the reviewed checks manually.')
    default_hooks = Path(subprocess.check_output(['git', 'rev-parse', '--git-path', 'hooks'], cwd=root, text=True).strip())
    if not default_hooks.is_absolute():
        default_hooks = root / default_hooks
    if not existing and any((default_hooks / name).is_file() for name in ('pre-commit', 'pre-push')):
        raise RuntimeError('Existing local hooks must be preserved and chained manually.')
    subprocess.run(['git', 'config', '--local', 'core.hooksPath', 'scripts/git-hooks'], cwd=root, check=True)
    print('Local pre-commit and pre-push checks installed. Global Git configuration unchanged.')
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except RuntimeError as error:
        print(str(error), file=sys.stderr)
        sys.exit(2)
