package database

var schemaV9 = []string{
	`ALTER TABLE platform_users ADD COLUMN auth_method TEXT NOT NULL DEFAULT 'password'
      CHECK(auth_method IN ('password','external'))`,
	`CREATE TABLE platform_external_identities (
      provider TEXT NOT NULL,
      subject TEXT NOT NULL,
      user_id TEXT NOT NULL UNIQUE REFERENCES platform_users(id) ON DELETE CASCADE,
      verified_at INTEGER NOT NULL,
      PRIMARY KEY(provider,subject)
    )`,
	`CREATE TABLE identity_bootstrap (
      id INTEGER PRIMARY KEY CHECK(id=1),
      admin_bootstrap_completed INTEGER NOT NULL CHECK(admin_bootstrap_completed IN (0,1)),
      admin_user_id TEXT REFERENCES platform_users(id),
      completed_at INTEGER,
      CHECK((admin_bootstrap_completed=0 AND admin_user_id IS NULL AND completed_at IS NULL) OR
            (admin_bootstrap_completed=1 AND admin_user_id IS NOT NULL AND completed_at IS NOT NULL))
    )`,
	`INSERT INTO identity_bootstrap(id,admin_bootstrap_completed,admin_user_id,completed_at)
      SELECT 1,1,id,created_at FROM platform_users WHERE role='admin' ORDER BY created_seq LIMIT 1`,
	`INSERT OR IGNORE INTO identity_bootstrap(id,admin_bootstrap_completed) VALUES(1,0)`,
	`CREATE UNIQUE INDEX platform_users_single_admin_idx ON platform_users(role) WHERE role='admin'`,
	`CREATE TABLE admin_recovery_tokens (
      token_hash TEXT PRIMARY KEY,
      admin_user_id TEXT NOT NULL REFERENCES platform_users(id) ON DELETE CASCADE,
      expires_at INTEGER NOT NULL,
      used_at INTEGER,
      created_at INTEGER NOT NULL
    )`,
	`CREATE INDEX admin_recovery_tokens_expiry_idx ON admin_recovery_tokens(expires_at,used_at)`,
}
