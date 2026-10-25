"""Synthetic-only regression tests; no real environment or remote is used."""
from contextlib import contextmanager
import hashlib
import importlib.util
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import zipfile


ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('public_source', ROOT / 'scripts/check-public-source.py')
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)
MARKER = b'-----BEGIN ' + b'PRIVATE KEY-----\nsynthetic fixture only\n'


@contextmanager
def working_directory(path):
    prior = Path.cwd()
    try:
        os.chdir(path)
        yield
    finally:
        os.chdir(prior)


class SourceRulesTest(unittest.TestCase):
    def test_runtime_exports_and_extensionless_private_keys_are_rejected(self):
        for name in ['export.sql', 'archive.7z', 'archive.rar', 'archive.tgz', 'data.sql.gz',
                     'id_ed25519', 'other/id_rsa', '.ssh/config', 'session.json',
                     'cookies.json', 'storageState.json', 'backup.SQL', 'app.sqlite3-wal']:
            with self.subTest(name=name):
                self.assertTrue(guard.forbidden_path(name))

    def test_private_markers_are_detected_in_unicode_exports(self):
        for encoding in ['utf-8', 'utf-8-sig', 'utf-16', 'utf-32', 'utf-16-le', 'utf-16-be']:
            with self.subTest(encoding=encoding):
                issues = list(guard.findings('synthetic.txt', MARKER.decode().encode(encoding)))
                self.assertTrue(any(kind == 'private-key' for _, _, kind in issues))

    def test_template_requires_secret_placeholders_without_exposing_values(self):
        synthetic = 'synthetic-' + 'X' * 32
        for value in ['', 'replace-with-your-key', 'replace-with-a-base64-encoded-32-byte-key',
                      '<your-key>', '${EXTERNAL_KEY}', '"" # template', 'placeholder-key']:
            self.assertFalse(list(guard.findings('.env.example', ('API_KEY=' + value).encode())))
        for value in [synthetic, '"' + synthetic + '" # note', '${KEY:-' + synthetic + '}']:
            issues = list(guard.findings('.env.example', ('API_KEY=' + value).encode()))
            self.assertTrue(any(kind == 'non-placeholder-secret-in-template' for _, _, kind in issues))
            self.assertNotIn(synthetic, repr(issues))
        self.assertFalse(list(guard.findings('.env.example', b'SESSION_TIMEOUT_SECONDS=3600\n')))

    def test_synthetic_sql_exception_is_pinned_and_does_not_exempt_secret_content(self):
        name = 'scripts/tests/fixtures/schema.sql'
        sample = b'CREATE TABLE synthetic_example(id INTEGER);\n'
        entry = {'sha256': hashlib.sha256(sample).hexdigest(), 'reason': 'Reviewed synthetic schema'}
        with patch.dict(guard.REVIEWED_DATA_FILES, {name: entry}):
            self.assertFalse(list(guard.findings(name, sample)))
            self.assertTrue(list(guard.findings(name, sample + b'-- changed\n')))
        entry['sha256'] = hashlib.sha256(MARKER).hexdigest()
        with patch.dict(guard.REVIEWED_DATA_FILES, {name: entry}):
            self.assertTrue(any(kind == 'private-key' for _, _, kind in guard.findings(name, MARKER)))
        with patch.dict(guard.REVIEWED_DATA_FILES, {'_private/schema.sql': entry}):
            self.assertTrue(guard.forbidden_path('_private/schema.sql'))
            self.assertFalse(guard.reviewed_data('_private/schema.sql', entry['sha256']))

    def test_archive_checks_nested_runtime_paths_and_template_contents(self):
        with tempfile.TemporaryDirectory(prefix='sparkpilot-archive-test-') as temp:
            archive = Path(temp) / 'test.zip'
            with zipfile.ZipFile(archive, 'w') as output:
                output.writestr('nested/session.json', '{}')
                output.writestr('web/.env.example', 'COMMUNICATION_KEY=synthetic-value')
            kinds = {kind for _, _, kind in guard.inspect_archive(archive)}
            self.assertIn('private-runtime-or-build-file', kinds)
            self.assertIn('non-placeholder-secret-in-template', kinds)

    def test_archived_symlink_requires_review(self):
        with tempfile.TemporaryDirectory(prefix='sparkpilot-symlink-test-') as temp:
            archive = Path(temp) / 'test.zip'
            info = zipfile.ZipInfo('link.txt')
            info.external_attr = 0o120777 << 16
            with zipfile.ZipFile(archive, 'w') as output:
                output.writestr(info, 'synthetic-target')
            self.assertTrue(any(kind == 'symlink-requires-review' for _, _, kind in guard.inspect_archive(archive)))


class GitInspectionTest(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory(prefix='sparkpilot-git-guard-test-')
        self.addCleanup(self.directory.cleanup)
        self.path = Path(self.directory.name)
        self.env = dict(os.environ, GIT_AUTHOR_NAME='Synthetic audit', GIT_AUTHOR_EMAIL='audit@example.test',
                        GIT_COMMITTER_NAME='Synthetic audit', GIT_COMMITTER_EMAIL='audit@example.test')
        self.git('init', '-q', '--initial-branch=main')

    def git(self, *args, hooks=False, check=True):
        command = ['git'] if hooks else ['git', '-c', 'core.hooksPath=' + str(self.path / 'no-hooks')]
        return subprocess.run([*command, *args], cwd=self.path, env=self.env, check=check,
                              stdout=subprocess.PIPE, stderr=subprocess.PIPE)

    def write(self, name, content):
        target = self.path / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(content)

    def commit(self, message='Synthetic fixture'):
        self.git('commit', '-qm', message)

    def test_all_historical_paths_are_checked_even_when_blob_content_is_shared(self):
        data = b'EXAMPLE=synthetic-only\n'
        self.write('public.txt', data)
        self.write('.env', data)
        self.git('add', 'public.txt', '.env')
        self.commit()
        self.git('rm', '-q', '.env')
        self.commit('Remove private path')
        with working_directory(self.path):
            issues = list(guard.inspect_history())
        self.assertTrue(any(name.endswith(':.env') and kind == 'private-runtime-or-build-file'
                            for name, _, kind in issues))

    def test_template_path_semantics_are_not_lost_to_blob_deduplication(self):
        data = b'EXAMPLE_KEY=synthetic-template-value\n'
        self.write('public.txt', data)
        self.write('.env.example', data)
        self.git('add', 'public.txt', '.env.example')
        self.commit()
        self.git('rm', '-q', '.env.example')
        self.commit()
        with working_directory(self.path):
            issues = list(guard.inspect_history())
        self.assertTrue(any(kind == 'non-placeholder-secret-in-template' for _, _, kind in issues))

    def test_outgoing_annotated_tag_and_tree_cannot_hide_private_paths(self):
        self.write('.env', b'EXAMPLE=synthetic-only\n')
        self.git('add', '.env')
        self.commit()
        self.git('tag', '-a', 'synthetic-tag', '-m', 'Synthetic tag')
        tag = self.git('rev-parse', 'synthetic-tag').stdout.decode().strip()
        tree = self.git('rev-parse', 'HEAD^{tree}').stdout.decode().strip()
        for oid in [tag, tree]:
            with self.subTest(object=oid), working_directory(self.path):
                self.assertTrue(any(name.endswith(':.env') for name, _, _ in guard.inspect_history([oid])))

    def test_cli_error_does_not_echo_invalid_revision_input(self):
        synthetic = 'synthetic-sensitive-input-' + 'Y' * 20
        result = subprocess.run([sys.executable, str(ROOT / 'scripts/check-public-source.py'), '--revision', synthetic],
                                cwd=self.path, capture_output=True)
        self.assertEqual(result.returncode, 2)
        self.assertNotIn(synthetic.encode(), result.stdout + result.stderr)

    def test_staged_contents_are_checked_when_worktree_is_cleaned_or_deleted(self):
        self.write('example.txt', MARKER)
        self.git('add', 'example.txt')
        self.write('example.txt', b'clean on disk\n')
        with working_directory(self.path):
            self.assertFalse(list(guard.inspect_worktree()))
            self.assertTrue(any(kind == 'private-key' for _, _, kind in guard.inspect_staged()))
        (self.path / 'example.txt').unlink()
        with working_directory(self.path):
            self.assertTrue(any(kind == 'private-key' for _, _, kind in guard.inspect_staged()))

    def test_unmerged_index_and_symlinks_are_not_silently_accepted(self):
        # Create a regular synthetic blob explicitly, without linking a real file.
        value = subprocess.check_output(['git', 'hash-object', '-w', '--stdin'], input=b'example', cwd=self.path).decode().strip()
        rows = f'100644 {value} 1\tconflict.txt\n120000 {value} 0\tlink.txt\n'
        subprocess.run(['git', 'update-index', '--index-info'], input=rows.encode(), cwd=self.path, check=True,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        with working_directory(self.path):
            kinds = {kind for _, _, kind in guard.inspect_staged()}
        self.assertIn('unmerged-index-entry', kinds)
        self.assertIn('symlink-requires-review', kinds)

    def install_hooks(self):
        for name in ['check-public-source.py', 'run-git-hook.py', 'install-git-hooks.py']:
            self.write('scripts/' + name, (ROOT / 'scripts' / name).read_bytes())
        for name in ['pre-commit', 'pre-push']:
            self.write('scripts/git-hooks/' + name, (ROOT / 'scripts/git-hooks' / name).read_bytes())
            (self.path / 'scripts/git-hooks' / name).chmod(0o755)
        subprocess.run([sys.executable, 'scripts/install-git-hooks.py'], cwd=self.path, check=True,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.git('add', 'scripts')
        self.commit('Install synthetic test tooling')

    def test_real_pre_commit_blocks_staged_secret_and_allows_clean_replacement(self):
        self.install_hooks()
        self.write('example.txt', MARKER)
        self.git('add', 'example.txt')
        self.write('example.txt', b'clean on disk\n')
        blocked = self.git('commit', '-qm', 'Must be blocked', hooks=True, check=False)
        self.assertNotEqual(blocked.returncode, 0)
        self.assertNotIn(MARKER, blocked.stdout + blocked.stderr)
        self.git('add', 'example.txt')
        self.git('commit', '-qm', 'Clean fixture', hooks=True)

    def test_real_pre_push_blocks_private_history_even_when_latest_tree_is_clean(self):
        self.install_hooks()
        remote = self.path / 'remote.git'
        self.git('init', '-q', '--bare', str(remote))
        self.git('remote', 'add', 'target', str(remote))
        self.git('push', 'target', 'main', hooks=True)
        before = self.git('--git-dir=' + str(remote), 'rev-parse', 'main').stdout
        self.write('public.txt', b'EXAMPLE=synthetic-only\n')
        self.write('.env', b'EXAMPLE=synthetic-only\n')
        self.git('add', 'public.txt', '.env')
        self.commit('Simulate an old clone bypassing hooks')
        self.git('rm', '-q', '.env')
        self.commit('Latest tree is clean')
        blocked = self.git('push', 'target', 'main', hooks=True, check=False)
        self.assertNotEqual(blocked.returncode, 0)
        self.assertEqual(before, self.git('--git-dir=' + str(remote), 'rev-parse', 'main').stdout)

    def test_pre_push_checks_outgoing_refs_without_publishing_unrelated_local_branch(self):
        self.install_hooks()
        remote = self.path / 'remote.git'
        self.git('init', '-q', '--bare', str(remote))
        self.git('remote', 'add', 'target', str(remote))
        self.git('checkout', '-qb', 'private-test')
        self.write('.env', b'EXAMPLE=synthetic-only\n')
        self.git('add', '.env')
        self.commit()
        self.git('checkout', '-q', 'main')
        self.write('public.txt', b'synthetic public change\n')
        self.git('add', 'public.txt')
        self.commit()
        self.git('push', 'target', 'main', hooks=True)
        self.assertFalse(self.git('--git-dir=' + str(remote), 'for-each-ref', 'refs/heads/private-test').stdout)

    def test_ignore_rules_cover_private_exports(self):
        self.write('.gitignore', (ROOT / '.gitignore').read_bytes())
        for name in ['export.sql', 'archive.7z', 'archive.rar', 'archive.tgz', 'id_ed25519', 'session.json']:
            with self.subTest(name=name):
                self.assertEqual(self.git('check-ignore', '-q', name, check=False).returncode, 0)


if __name__ == '__main__':
    unittest.main()
