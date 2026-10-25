"""Check a Git worktree or ZIP export. Report locations/types, never values.

This is a publication guard, not a substitute for reviewing history, images,
deployment settings, or registry layers. Synthetic tests are scanned too.
"""
import argparse
import hashlib
import ipaddress
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import zipfile


PRIVATE_DIRS = {
    '_private', 'backups', 'login-state', 'error-screenshots', 'node_modules',
    'dist', 'test-results', 'playwright-report', '.cache', '.git', 'artifacts', '.ssh',
}
PRIVATE_SUFFIXES = (
    '.pem', '.key', '.p12', '.pfx', '.jks', '.log', '.dump', '.bak',
    '.sqlite', '.sqlite3', '.db', '.db3', '.exe', '.zip', '.tar', '.gz',
    '.sql', '.7z', '.rar', '.tgz', '.bz2', '.xz', '.backup',
)
PRIVATE_NAMES = {
    'id_rsa', 'id_dsa', 'id_ecdsa', 'id_ed25519',
    'session.json', 'sessions.json', 'cookie.json', 'cookies.json',
}
# Only reviewed synthetic SQL/archive fixtures can receive a path exception.
# Add an exact repository-relative path, SHA-256 and review reason here.
# Credentials, runtime paths and secret-content findings cannot be exempted.
REVIEWED_DATA_FILES = {}
DATA_SUFFIXES = ('.sql', '.zip', '.tar', '.gz', '.7z', '.rar', '.tgz', '.bz2', '.xz')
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
SECRET_VARIABLE = re.compile(r'(?:^|_)(?:KEY|TOKEN|PASSWORD|SECRET|COOKIE|SESSION)$', re.I)


def forbidden_path(name):
    p = PurePosixPath(name)
    lowered = tuple(part.casefold() for part in p.parts)
    base = p.name.casefold()
    if name in RETIRED_PRIVATE_PATHS:
        return True
    if p.is_absolute() or '..' in p.parts:
        return True
    if any(part in PRIVATE_DIRS for part in lowered):
        return True
    if name.startswith(('web/testweb/', '视频图片/')):
        return True
    if base == '.env' or (base.startswith('.env.') and base != '.env.example'):
        return True
    return (base in PRIVATE_NAMES or base.endswith(PRIVATE_SUFFIXES)
            or re.search(r'\.(?:sqlite3?|db3?)-', base) is not None
            or base.startswith(('storage-state', 'storagestate')))


def decode_text(data):
    # Windows exports may be UTF-16/32. Check BOMs before the binary heuristic.
    for bom, encoding in ((b'\xff\xfe\x00\x00', 'utf-32'), (b'\x00\x00\xfe\xff', 'utf-32'),
                          (b'\xff\xfe', 'utf-16'), (b'\xfe\xff', 'utf-16')):
        if data.startswith(bom):
            try:
                return data.decode(encoding)
            except UnicodeError:
                return None
    if b'\0' in data:
        sample = data[:1024]
        for start, encoding in ((1, 'utf-16-le'), (0, 'utf-16-be')):
            portion = sample[start::2]
            if portion and portion.count(0) / len(portion) > 0.8:
                try:
                    return data.decode(encoding)
                except UnicodeError:
                    pass
        return None
    try:
        return data.decode('utf-8-sig')
    except UnicodeDecodeError:
        return None  # Images and other binaries still need a separate review.


def content_findings(data):
    source = decode_text(data)
    if source is None:
        return
    for number, line in enumerate(source.splitlines(), 1):
        for kind, pattern in PATTERNS.items():
            if pattern.search(line):
                yield number, kind
        for match in IPV4.finditer(line):
            try:
                address = ipaddress.IPv4Address(match.group())
            except ipaddress.AddressValueError:
                continue
            # Local listeners and documentation networks are safe examples.
            if not (address.is_loopback or address.is_unspecified
                    or any(address in ipaddress.IPv4Network(net) for net in
                           ('192.0.2.0/24', '198.51.100.0/24', '203.0.113.0/24'))):
                yield number, 'non-example-ip-address'


def template_findings(name, data):
    if PurePosixPath(name).name.casefold() != '.env.example':
        return
    source = decode_text(data)
    if source is None:
        yield 0, 'unreadable-configuration-template'
        return
    for number, line in enumerate(source.splitlines(), 1):
        match = re.match(r'\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)', line)
        if not match or not SECRET_VARIABLE.search(match[1]):
            continue
        value = match[2].strip()
        if value.startswith(('"', "'")):
            end = value.find(value[0], 1)
            if end < 0 or value[end + 1:].strip().split('#', 1)[0].strip():
                yield number, 'invalid-secret-template-value'
                continue
            value = value[1:end]
        else:
            value = value.split('#', 1)[0].strip()
        placeholder = (not value or value in {'changeme', 'change-me', 'replace-me'}
                       or re.fullmatch(r'(?:replace-with|your|example|placeholder)[-_][A-Za-z0-9_-]+', value)
                       or re.fullmatch(r'<(?:your|example|replace)[-_][A-Za-z0-9_-]+>', value)
                       or re.fullmatch(r'\$\{[A-Za-z_][A-Za-z0-9_]*\}', value))
        if not placeholder:
            yield number, 'non-placeholder-secret-in-template'


def reviewed_data(name, digest):
    entry = REVIEWED_DATA_FILES.get(name)
    if not entry or not entry.get('reason', '').strip() or entry.get('sha256') != digest:
        return False
    p = PurePosixPath(name)
    # An exception only addresses a data extension, never a runtime directory,
    # credential filename, retired private path, or environment file.
    return p.name.casefold().endswith(DATA_SUFFIXES) and not forbidden_path(name + '.reviewed')


def path_findings(name, digest):
    if forbidden_path(name) and not reviewed_data(name, digest):
        yield 0, 'private-runtime-or-build-file'


def findings(name, data):
    for number, kind in path_findings(name, hashlib.sha256(data).hexdigest()):
        yield name, number, kind
    for number, kind in template_findings(name, data):
        yield name, number, kind
    for number, kind in content_findings(data):
        yield name, number, kind


class GitBlobs:
    """Read objects in one Git process; never consult working-tree contents."""
    def __enter__(self):
        self.process = subprocess.Popen(['git', 'cat-file', '--batch'], stdin=subprocess.PIPE,
                                        stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        return self

    def read(self, oid):
        self.process.stdin.write(oid.encode('ascii') + b'\n')
        self.process.stdin.flush()
        header = self.process.stdout.readline().split()
        if len(header) != 3 or header[1] != b'blob':
            raise RuntimeError('Unable to read a Git blob (value redacted)')
        size = int(header[2])
        data = self.process.stdout.read(size)
        if len(data) != size or self.process.stdout.read(1) != b'\n':
            raise RuntimeError('Incomplete Git object read')
        return data

    def __exit__(self, *_):
        self.process.stdin.close()
        self.process.stdout.close()
        self.process.wait()


def inspect_entries(entries):
    cache = {}
    with GitBlobs() as blobs:
        for label, name, mode, oid in entries:
            if mode == '120000':
                yield label, 0, 'symlink-requires-review'
                continue
            if mode == '160000':
                yield label, 0, 'gitlink-requires-review'
                continue
            data = None
            if oid not in cache:
                data = blobs.read(oid)
                cache[oid] = (hashlib.sha256(data).hexdigest(), list(content_findings(data)))
            digest, issues = cache[oid]
            for number, kind in path_findings(name, digest):
                yield label, number, kind
            # Template semantics depend on the path even if its blob is shared.
            if PurePosixPath(name).name.casefold() == '.env.example':
                if data is None:
                    data = blobs.read(oid)
                for number, kind in template_findings(name, data):
                    yield label, number, kind
            for number, kind in issues:
                yield label, number, kind


def inspect_archive(path):
    with zipfile.ZipFile(path) as archive:
        for info in archive.infolist():
            if not info.is_dir():
                if (info.external_attr >> 16) & 0o170000 == 0o120000:
                    yield info.filename, 0, 'symlink-requires-review'
                else:
                    yield from findings(info.filename, archive.read(info))


def git_output(*args, text=False, cwd=None):
    return subprocess.check_output(['git', *args], text=text, cwd=cwd, stderr=subprocess.DEVNULL)


def inspect_worktree():
    root = Path(git_output('rev-parse', '--show-toplevel', text=True).strip()).resolve()
    result = subprocess.run(['git', 'ls-files', '-z', '--cached', '--others', '--exclude-standard'],
                            cwd=root, check=True, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    for name in sorted(set(result.stdout.decode('utf-8').split('\0')) - {''}):
        path = root / name
        if path.is_symlink() or not path.resolve().is_relative_to(root):
            yield name, 0, 'symlink-or-outside-worktree-file'
            continue
        if path.is_file():
            yield from findings(name, path.read_bytes())


def inspect_staged():
    records = git_output('ls-files', '--stage', '-z', '--full-name')
    entries = []
    for record in records.split(b'\0'):
        if not record:
            continue
        metadata, path = record.split(b'\t', 1)
        mode, oid, stage = metadata.decode('ascii').split()
        name = path.decode('utf-8')
        if stage != '0':
            yield name, 0, 'unmerged-index-entry'
        else:
            entries.append((name, name, mode, oid))
    yield from inspect_entries(entries)


def inspect_history(revisions=None):
    """Check every historical path; deduplicate content only, never filenames."""
    roots = []
    trees = []
    if revisions:
        for revision in revisions:
            oid = git_output('rev-parse', '--verify', '--end-of-options', revision + '^{}', text=True).strip()
            kind = git_output('cat-file', '-t', oid, text=True).strip()
            if kind == 'commit':
                roots.append(oid)
            elif kind == 'tree':
                trees.append(oid)
            else:
                yield oid[:12], 0, 'unsupported-outgoing-object-type'
    commits = git_output('rev-list', *roots, text=True).splitlines() if roots else []
    if not revisions:
        commits = git_output('rev-list', '--all', text=True).splitlines()
        # Some development tools keep tree snapshots outside normal branches.
        refs = git_output('for-each-ref', '--format=%(objecttype) %(objectname)', text=True)
        for row in refs.splitlines():
            kind, oid = row.split()
            if kind == 'tag':
                oid = git_output('rev-parse', '--verify', oid + '^{}', text=True).strip()
                kind = git_output('cat-file', '-t', oid, text=True).strip()
            if kind == 'tree':
                trees.append(oid)
            elif kind != 'commit':
                yield oid[:12], 0, 'unsupported-outgoing-object-type'
    commits.extend(trees)
    seen = set()

    def entries():
        for commit in dict.fromkeys(commits):
            tree = git_output('ls-tree', '-rz', '--full-tree', commit)
            for record in tree.split(b'\0'):
                if not record:
                    continue
                metadata, path = record.split(b'\t', 1)
                mode, _, oid = metadata.decode('ascii').split()
                name = path.decode('utf-8')
                identity = (name, mode, oid)
                if identity in seen:
                    continue
                seen.add(identity)
                yield f'{commit[:12]}:{name}', name, mode, oid
    yield from inspect_entries(entries())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--archive', type=Path, help='Inspect an exported ZIP instead of the worktree')
    mode.add_argument('--history', action='store_true', help='Inspect all reachable Git history')
    mode.add_argument('--staged', action='store_true', help='Inspect exact contents of the Git index')
    mode.add_argument('--revision', action='append', help='Inspect history reachable from outgoing commit/tag objects')
    args = parser.parse_args()
    issues = list(inspect_archive(args.archive) if args.archive else inspect_staged() if args.staged else
                  inspect_history(args.revision) if args.history or args.revision else inspect_worktree())
    for name, line, kind in issues:
        print(f'{name}:{line}: {kind} (value redacted)')
    print(f'Public source guard: {len(issues)} finding(s). Binary contents/history need separate review.')
    return 1 if issues else 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (OSError, ValueError, RuntimeError, subprocess.CalledProcessError, zipfile.BadZipFile):
        print('Source inspection could not complete. No values disclosed; publication blocked.', file=sys.stderr)
        sys.exit(2)
