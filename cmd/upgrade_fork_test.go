package main

import (
	"slices"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func recordedForkMigrations(t *testing.T, db *sqlx.DB) []string {
	t.Helper()
	var ids []string
	if err := db.Select(&ids, `SELECT jsonb_array_elements_text(value) FROM settings WHERE key = $1`, forkMigrationsKey); err != nil {
		t.Fatal(err)
	}
	return ids
}

func conversationLinksExists(t *testing.T, db *sqlx.DB) bool {
	t.Helper()
	var exists bool
	if err := db.Get(&exists, `SELECT to_regclass('conversation_links') IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	return exists
}

// A database already past every upstream version still gets the fork migrations, which only compare by id.
func TestForkMigrationsRunPastUpstreamVersions(t *testing.T) {
	db := testutil.NewDB(t, "fork_migrations_past_upstream")
	db.MustExec(`INSERT INTO settings (key, value) VALUES ('migrations', '["v2.10.0-rc.3", "v99.0.0"]'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	db.MustExec(`DROP TABLE conversation_links`)

	if err := runForkMigrations(db, nil, forkMigList); err != nil {
		t.Fatal(err)
	}
	if !conversationLinksExists(t, db) {
		t.Fatal("conversation_links not created")
	}
	if got := recordedForkMigrations(t, db); !slices.Equal(got, []string{"zebbra-0001-conversation-links"}) {
		t.Fatalf("recorded fork migrations %v", got)
	}
	var upstream string
	db.Get(&upstream, `SELECT value->>-1 FROM settings WHERE key = 'migrations'`)
	if upstream != "v99.0.0" {
		t.Fatalf("upstream migrations touched, last is %q", upstream)
	}
}

// A recorded fork migration does not run again, a new one appended to the list does, in list order.
func TestForkMigrationsRunOnceInOrder(t *testing.T) {
	db := testutil.NewDB(t, "fork_migrations_once")
	var ran []string
	step := func(id string) migFunc {
		return migFunc{id, func(*sqlx.DB, stuffbin.FileSystem, *koanf.Koanf) error {
			ran = append(ran, id)
			return nil
		}}
	}
	list := []migFunc{step("test-0001"), step("test-0002")}
	for range 2 {
		if err := runForkMigrations(db, nil, list); err != nil {
			t.Fatal(err)
		}
	}
	list = append(list, step("test-0003"))
	if err := runForkMigrations(db, nil, list); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ran, []string{"test-0001", "test-0002", "test-0003"}) {
		t.Fatalf("ran %v", ran)
	}
	pending, err := getPendingForkMigrations(db, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("%d fork migrations still pending", len(pending))
	}
}

// On a fresh install schema.sql already has conversation_links: the fork migration is a no-op and keeps its rows.
func TestForkMigrationsNoOpAfterSchema(t *testing.T) {
	db := testutil.NewDB(t, "fork_migrations_fresh")
	var contactID, inboxID, statusID int
	db.Get(&contactID, `INSERT INTO users (type, email, first_name) VALUES ('contact', 'fork-mig@example.test', 'C') RETURNING id`)
	db.Get(&inboxID, `INSERT INTO inboxes (channel, name) VALUES ('email', 'fork-mig') RETURNING id`)
	db.Get(&statusID, `SELECT id FROM conversation_statuses LIMIT 1`)
	var a, b int
	db.Get(&a, `INSERT INTO conversations (contact_id, inbox_id, status_id) VALUES ($1, $2, $3) RETURNING id`, contactID, inboxID, statusID)
	db.Get(&b, `INSERT INTO conversations (contact_id, inbox_id, status_id) VALUES ($1, $2, $3) RETURNING id`, contactID, inboxID, statusID)
	db.MustExec(`INSERT INTO conversation_links (conversation_id, linked_conversation_id, link_type) VALUES ($1, $2, 'related')`, a, b)

	if err := runForkMigrations(db, nil, forkMigList); err != nil {
		t.Fatal(err)
	}
	var links int
	db.Get(&links, `SELECT COUNT(*) FROM conversation_links`)
	if links != 1 {
		t.Fatalf("%d links after the fork migration, want 1", links)
	}
}
