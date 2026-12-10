package main

import (
	"encoding/json"
	"fmt"
	"log"
	"slices"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/migrations"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/stuffbin"
)

// forkMigList holds the schema changes of this fork, apart from upstream's semver chain in migList, so that they never
// take or collide with an upstream version. Each id runs once, in list order, after upstream's migrations, and is
// recorded in the settings key fork_migrations. Append new ids, never reorder or rename them. When a feature is
// upstreamed, its migration moves to the version the maintainer assigns.
var forkMigList = []migFunc{
	{"zebbra-0001-conversation-links", migrations.Fork0001ConversationLinks},
}

const forkMigrationsKey = "fork_migrations"

// getPendingForkMigrations returns the fork migrations not yet recorded, in list order.
func getPendingForkMigrations(db *sqlx.DB, list []migFunc) ([]migFunc, error) {
	var raw []byte
	if err := db.Get(&raw, `SELECT COALESCE((SELECT value FROM settings WHERE key = $1), '[]'::jsonb)`, forkMigrationsKey); err != nil {
		if dbutil.IsTableNotExistError(err) {
			return list, nil
		}
		return nil, err
	}
	var done []string
	if err := json.Unmarshal(raw, &done); err != nil {
		return nil, fmt.Errorf("reading %s: %w", forkMigrationsKey, err)
	}
	var pending []migFunc
	for _, m := range list {
		if !slices.Contains(done, m.version) {
			pending = append(pending, m)
		}
	}
	return pending, nil
}

// runForkMigrations runs and records the pending fork migrations. Call it after upstream's migrations.
func runForkMigrations(db *sqlx.DB, fs stuffbin.FileSystem, list []migFunc) error {
	pending, err := getPendingForkMigrations(db, list)
	if err != nil {
		return fmt.Errorf("checking fork migrations: %w", err)
	}
	for _, m := range pending {
		log.Printf("running fork migration %s", m.version)
		if err := m.fn(db, fs, ko); err != nil {
			return fmt.Errorf("running fork migration %s: %w", m.version, err)
		}
		if _, err := db.Exec(`INSERT INTO settings (key, value) VALUES ($1, JSONB_BUILD_ARRAY($2::TEXT))
			ON CONFLICT (key) DO UPDATE SET value = settings.value || EXCLUDED.value`, forkMigrationsKey, m.version); err != nil {
			return fmt.Errorf("recording fork migration %s: %w", m.version, err)
		}
	}
	return nil
}

// checkPendingForkMigrations stops startup while fork migrations are pending, as checkPendingUpgrade does for upstream's.
func checkPendingForkMigrations(db *sqlx.DB) {
	pending, err := getPendingForkMigrations(db, forkMigList)
	if err != nil {
		log.Fatalf("error checking fork migrations: %v", err)
	}
	if len(pending) == 0 {
		return
	}
	var ids []string
	for _, m := range pending {
		ids = append(ids, m.version)
	}
	log.Fatalf(`there are %d pending fork database upgrade(s): %v. Backup the database and run libredesk --upgrade`, len(pending), ids)
}
