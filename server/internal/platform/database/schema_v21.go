package database

var schemaV21 = []string{
	`ALTER TABLE douyin_login_attempts ADD COLUMN expected_uid TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE douyin_login_attempts ADD COLUMN maintenance_recorded INTEGER NOT NULL DEFAULT 0 CHECK(maintenance_recorded IN (0,1))`,
	`UPDATE douyin_login_attempts SET maintenance_recorded=1 WHERE status='logged_in'`,
	`CREATE TABLE douyin_login_maintenance (
      binding_id INTEGER PRIMARY KEY REFERENCES douyin_bindings(id),
      stage TEXT NOT NULL CHECK(stage IN ('first','second','routine')),
      started_at INTEGER NOT NULL, completed_at INTEGER, last_login_at INTEGER
    )`,
	// Existing bindings start in routine maintenance, never in a fabricated new-account stage.
	`INSERT INTO douyin_login_maintenance(binding_id,stage,started_at,last_login_at)
      SELECT b.id,'routine',b.started_at,
        (SELECT MAX(l.finished_at) FROM douyin_login_attempts l WHERE l.status='logged_in'
          AND l.douyin_uid=b.douyin_uid AND l.owner_user_id=b.owner_user_id
          AND l.owner_lifecycle_no=b.owner_lifecycle_no AND l.finished_at>=b.started_at)
      FROM douyin_bindings b WHERE b.ended_at IS NULL`,
	`CREATE TABLE support_revision (id INTEGER PRIMARY KEY CHECK(id=1),value INTEGER NOT NULL)`,
	`INSERT INTO support_revision VALUES(1,1)`,
	`ALTER TABLE support_contacts ADD COLUMN content_revision INTEGER NOT NULL DEFAULT 0`,
	`UPDATE support_contacts SET content_revision=1 WHERE visible=1`,
	`CREATE TABLE support_reads (
      owner_user_id TEXT NOT NULL, owner_lifecycle_no INTEGER NOT NULL,
      revision INTEGER NOT NULL, updated_at INTEGER NOT NULL,
      PRIMARY KEY(owner_user_id,owner_lifecycle_no),
      FOREIGN KEY(owner_user_id,owner_lifecycle_no) REFERENCES platform_account_lifecycles(user_id,lifecycle_no)
    )`,
	`CREATE TRIGGER support_contact_published AFTER INSERT ON support_contacts WHEN NEW.visible=1 BEGIN
      UPDATE support_revision SET value=value+1 WHERE id=1;
      UPDATE support_contacts SET content_revision=(SELECT value FROM support_revision WHERE id=1) WHERE id=NEW.id;
    END`,
	`CREATE TRIGGER support_contact_changed AFTER UPDATE OF title,summary,description,kind,visible,image_data,image_mime ON support_contacts
      WHEN NEW.visible=1 AND (OLD.visible=0 OR OLD.title IS NOT NEW.title OR OLD.summary IS NOT NEW.summary
        OR OLD.description IS NOT NEW.description OR OLD.kind IS NOT NEW.kind
        OR OLD.image_data IS NOT NEW.image_data OR OLD.image_mime IS NOT NEW.image_mime)
      BEGIN UPDATE support_revision SET value=value+1 WHERE id=1;
        UPDATE support_contacts SET content_revision=(SELECT value FROM support_revision WHERE id=1) WHERE id=NEW.id;
      END`,
	`CREATE TRIGGER support_field_added AFTER INSERT ON support_contact_fields
      WHEN EXISTS(SELECT 1 FROM support_contacts WHERE id=NEW.contact_id AND visible=1)
      BEGIN UPDATE support_revision SET value=value+1 WHERE id=1;
        UPDATE support_contacts SET content_revision=(SELECT value FROM support_revision WHERE id=1) WHERE id=NEW.contact_id;
      END`,
	`CREATE TRIGGER support_field_removed AFTER DELETE ON support_contact_fields
      WHEN EXISTS(SELECT 1 FROM support_contacts WHERE id=OLD.contact_id AND visible=1)
      BEGIN UPDATE support_revision SET value=value+1 WHERE id=1;
        UPDATE support_contacts SET content_revision=(SELECT value FROM support_revision WHERE id=1) WHERE id=OLD.contact_id;
      END`,
	`CREATE TRIGGER support_field_changed AFTER UPDATE OF label,value,button_label ON support_contact_fields
      WHEN (OLD.label IS NOT NEW.label OR OLD.value IS NOT NEW.value OR OLD.button_label IS NOT NEW.button_label)
        AND EXISTS(SELECT 1 FROM support_contacts WHERE id=NEW.contact_id AND visible=1)
      BEGIN UPDATE support_revision SET value=value+1 WHERE id=1;
        UPDATE support_contacts SET content_revision=(SELECT value FROM support_revision WHERE id=1) WHERE id=NEW.contact_id;
      END`,
}
