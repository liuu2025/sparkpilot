"""Export a reviewed Git revision, never the whole local work directory."""
import argparse
from pathlib import Path
import subprocess
import sys
import tempfile


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--ref', default='HEAD', help='Reviewed commit/tree; defaults to HEAD')
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    revision = subprocess.check_output(['git', 'rev-parse', '--verify', args.ref + '^{tree}'], text=True).strip()
    with tempfile.TemporaryDirectory(prefix='sparkpilot-export-') as temp:
        archive = Path(temp) / 'source.zip'
        subprocess.run(['git', 'archive', '--format=zip', '-o', str(archive), revision], check=True)
        subprocess.run([sys.executable, 'scripts/check-public-source.py', '--archive', str(archive)], check=True)
        args.output.parent.mkdir(parents=True, exist_ok=True)
        if args.output.exists():
            raise FileExistsError('Refusing to overwrite an existing export')
        args.output.write_bytes(archive.read_bytes())
    print('Reviewed source exported. No untracked local files were included.')


if __name__ == '__main__':
    main()
