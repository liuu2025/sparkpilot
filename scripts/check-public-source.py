"""Check a Git worktree or ZIP export. Report locations/types, never values.

This is a publication guard, not a substitute for reviewing history, images,
deployment settings, or registry layers. Synthetic tests are scanned too.
"""
import argparse
import ipaddress
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import zipfile


PRIVATE_DIRS = {
    '_private', 'backups', 'login-state', 'error-screenshots', 'node_modules',
    'dist', 'test-results', 'playwright-report', '.cache', '.git', 'artifacts',
}
PRIVATE_SUFFIXES = (
    '.pem', '.key', '.p12', '.pfx', '.jks', '.log', '.dump', '.bak',
    '.sqlite', '.db', '.exe', '.zip', '.tar', '.tar.gz',
)
RETIRED_PRIVATE_PATHS = {
    'DEPLOYMENT.md', 'docs/部署与运维.md', 'web/app/scripts/live-smoke.mjs',
    'server/internal/modules/support/default-qq.jpg',
    'web/app/src/modules/support/assets/sparkpilot-qq-group.jpg',
}
PATTERNS = {
    'private-key': re.compile(r'-----BEGIN (?:RSA |EC |DSA |OPENSSH |ENCRYPTED )?' + r'PRIVATE KEY-----'),
    'credential-token': re.compile(r'\b(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}|AKIA[A-Z0-9]{16}|sec_[A-Za-z0-9_]{16,})\b'),
    'absolute-windows-path': re.compile(r'\b[A-Za-z]:[\\/][A-Za-z0-9_.-]+[\\/]'),
    'personal-unix-home': re.compile(r'/(?:Users|home)/[A-Za-z0-9_.-]+/'),
}
IPV4 = re.compile(r'(?<![\w.])(?:\d{1,3}\.){3}\d{1,3}(?![\w.])')


def forbidden_path(name):
    p = PurePosixPath(name)
    if name in RETIRED_PRIVATE_PATHS:
        return True
    if p.is_absolute() or '..' in p.parts:
        return True
    if any(part in PRIVATE_DIRS for part in p.parts):
        return True
    if name.startswith(('web/testweb/', '视频图片/')):
        return True
    if p.name == '.env' or (p.name.startswith('.env.') and p.name != '.env.example'):
        return True
    return (p.name.endswith(PRIVATE_SUFFIXES) or '.sqlite-' in p.name
            or '.db-' in p.name or p.name.startswith('storage-state'))


def findings(name, data):
    if forbidden_path(name):
        yield name, 0, 'private-runtime-or-build-file'
    if b'\0' in data:
        return
    try:
        source = data.decode('utf-8-sig')
    except UnicodeDecodeError:
        return  # Binary assets require a separate visual/metadata review.
    for number, line in enumerate(source.splitlines(), 1):
        for kind, pattern in PATTERNS.items():
            if pattern.search(line):
                yield name, number, kind
        for match in IPV4.finditer(line):
            try:
                address = ipaddress.IPv4Address(match.group())
            except ipaddress.AddressValueError:
                continue
            # Local listeners and documentation networks are safe examples.
            if not (address.is_loopback or address.is_unspecified
                    or any(address in ipaddress.IPv4Network(net) for net in
                           ('192.0.2.0/24', '198.51.100.0/24', '203.0.113.0/24'))):
                yield name, number, 'non-example-ip-address'


def inspect_archive(path):
    with zipfile.ZipFile(path) as archive:
        for info in archive.infolist():
            if not info.is_dir():
                yield from findings(info.filename, archive.read(info))


def inspect_worktree():
    result = subprocess.run(['git', 'ls-files', '-z', '--cached', '--others', '--exclude-standard'],
                            check=True, stdout=subprocess.PIPE)
    for name in sorted(set(result.stdout.decode('utf-8').split('\0')) - {''}):
        path = Path(name)
        if path.is_file():
            yield from findings(name, path.read_bytes())


def inspect_history():
    """Inspect reachable files, including old names, to catch history reintroduction."""
    objects = subprocess.check_output(['git', 'rev-list', '--objects', '--all']).decode('utf-8')
    for entry in objects.splitlines():
        oid, _, name = entry.partition(' ')
        if not name:
            continue
        kind = subprocess.check_output(['git', 'cat-file', '-t', oid]).strip()
        if kind == b'blob':
            data = subprocess.check_output(['git', 'cat-file', 'blob', oid])
            for path, line, issue in findings(name, data):
                yield f'{oid[:12]}:{path}', line, issue


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--archive', type=Path, help='Inspect an exported ZIP instead of the worktree')
    parser.add_argument('--history', action='store_true', help='Inspect all reachable Git history')
    args = parser.parse_args()
    if args.archive and args.history:
        parser.error('--archive and --history are mutually exclusive')
    issues = list(inspect_archive(args.archive) if args.archive else
                  inspect_history() if args.history else inspect_worktree())
    for name, line, kind in issues:
        print(f'{name}:{line}: {kind} (value redacted)')
    print(f'Public source guard: {len(issues)} finding(s). Binary contents/history need separate review.')
    return 1 if issues else 0


if __name__ == '__main__':
    sys.exit(main())
