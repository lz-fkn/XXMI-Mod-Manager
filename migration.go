//go:build windows && amd64

package main

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"time"
)

const modsTableSchema = `CREATE TABLE IF NOT EXISTS mods (
	uuid TEXT PRIMARY KEY,
	name TEXT,
	description TEXT,
	source_url TEXT,
	preview BLOB,
	installed INTEGER DEFAULT 0,
	character TEXT DEFAULT '',
	is_nsfw INTEGER DEFAULT 0
);`

func migrateModsTable(db *sql.DB, dbPath string) error {
	columns, err := tableColumns(db, "mods")
	if err != nil {
		return err
	}

	if len(columns) == 0 {
		_, err := db.Exec(modsTableSchema)
		return err
	}

	if columns["loader"] || columns["install_cmd"] {
		backupPath := fmt.Sprintf("%s.bak-%s", dbPath, time.Now().Format("20060102-150405"))

		if _, err := db.Exec("VACUUM INTO ?", backupPath); err != nil {
			if copyErr := copyFile(dbPath, backupPath); copyErr != nil {
				return fmt.Errorf("could not back up database: %v", copyErr)
			}
		}
		fmt.Printf("[db] backed up database to %s\n", backupPath)

		if err := rebuildModsTable(db, columns); err != nil {
			return fmt.Errorf("could not remove legacy columns: %v", err)
		}

		if columns, err = tableColumns(db, "mods"); err != nil {
			return err
		}

		_, _ = db.Exec("VACUUM")
	}

	if !columns["character"] {
		if _, err := db.Exec("ALTER TABLE mods ADD COLUMN character TEXT DEFAULT ''"); err != nil {
			return fmt.Errorf("could not add character column: %v", err)
		}
	}

	if !columns["is_nsfw"] {
		if _, err := db.Exec("ALTER TABLE mods ADD COLUMN is_nsfw INTEGER DEFAULT 0"); err != nil {
			return fmt.Errorf("could not add is_nsfw column: %v", err)
		}
	}

	return nil
}

func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

func rebuildModsTable(db *sql.DB, columns map[string]bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DROP TABLE IF EXISTS mods_migrated"); err != nil {
		return err
	}

	if _, err := tx.Exec(`CREATE TABLE mods_migrated (
		uuid TEXT PRIMARY KEY,
		name TEXT,
		description TEXT,
		source_url TEXT,
		preview BLOB,
		installed INTEGER DEFAULT 0,
		character TEXT DEFAULT '',
		is_nsfw INTEGER DEFAULT 0
	)`); err != nil {
		return err
	}

	columnOr := func(column, fallback string) string {
		if columns[column] {
			return column
		}
		return fallback
	}

	copyQuery := fmt.Sprintf(`INSERT INTO mods_migrated
		(uuid, name, description, source_url, preview, installed, character, is_nsfw)
		SELECT %s, %s, %s, %s, %s, %s, %s, %s FROM mods`,
		columnOr("uuid", "uuid"),
		columnOr("name", "''"),
		columnOr("description", "''"),
		columnOr("source_url", "''"),
		columnOr("preview", "NULL"),
		columnOr("installed", "0"),
		columnOr("character", "''"),
		columnOr("is_nsfw", "0"),
	)
	if _, err := tx.Exec(copyQuery); err != nil {
		return err
	}

	if _, err := tx.Exec("DROP TABLE mods"); err != nil {
		return err
	}
	if _, err := tx.Exec("ALTER TABLE mods_migrated RENAME TO mods"); err != nil {
		return err
	}

	return tx.Commit()
}

func copyFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	return err
}
