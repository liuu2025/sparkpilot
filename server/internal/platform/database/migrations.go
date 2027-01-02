package database

import (
	"database/sql"
	"fmt"
)

type migration struct {
	version    int
	statements []string
}

var migrations = []migration{
	{version: 1, statements: schemaV1},
	{version: 2, statements: schemaV2},
	{version: 3, statements: schemaV3},
	{version: 4, statements: schemaV4},
	{version: 5, statements: schemaV5},
	{version: 6, statements: schemaV6},
	{version: 7, statements: schemaV7},
	{version: 8, statements: schemaV8},
	{version: 9, statements: schemaV9},
	{version: 10, statements: schemaV10},
	{version: 11, statements: schemaV11},
	{version: 12, statements: schemaV12},
	{version: 13, statements: schemaV13},
	{version: 14, statements: schemaV14},
	{version: 15, statements: schemaV15},
	{version: 16, statements: schemaV16},
	{version: 17, statements: schemaV17},
	{version: 18, statements: schemaV18},
	{version: 19, statements: schemaV19},
	{version: 20, statements: schemaV20},
	{version: 21, statements: schemaV21},
	{version: 22, statements: schemaV22},
	{version: 23, statements: schemaV23},
	{version: 24, statements: schemaV24},
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
      version INTEGER PRIMARY KEY,
      applied_at INTEGER NOT NULL
    )`); err != nil {
		return err
	}
	for _, item := range migrations {
		var exists int
		err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE version = ?", item.version).Scan(&exists)
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		for _, statement := range item.statements {
			if _, err = tx.Exec(statement); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %d: %w", item.version, err)
			}
		}
		if _, err = tx.Exec("INSERT INTO schema_migrations(version, applied_at) VALUES (?, unixepoch('subsec') * 1000)", item.version); err != nil {
			tx.Rollback()
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
