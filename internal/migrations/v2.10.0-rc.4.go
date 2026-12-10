package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC4 adds conversation links for merged, split and related conversations.
func V2_10_0_RC4(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS conversation_links (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ DEFAULT NOW(),
			conversation_id BIGINT REFERENCES conversations(id) ON DELETE CASCADE ON UPDATE CASCADE NOT NULL,
			linked_conversation_id BIGINT REFERENCES conversations(id) ON DELETE CASCADE ON UPDATE CASCADE NOT NULL,
			link_type TEXT NOT NULL,
			created_by BIGINT REFERENCES users(id) ON DELETE SET NULL ON UPDATE CASCADE,
			CONSTRAINT constraint_conversation_links_on_link_type CHECK (link_type IN ('merged', 'split', 'related')),
			CONSTRAINT constraint_conversation_links_not_self CHECK (conversation_id <> linked_conversation_id)
		);
		CREATE UNIQUE INDEX IF NOT EXISTS index_unique_conversation_links_on_pair ON conversation_links (LEAST(conversation_id, linked_conversation_id), GREATEST(conversation_id, linked_conversation_id));
		CREATE INDEX IF NOT EXISTS index_conversation_links_on_linked_conversation_id ON conversation_links (linked_conversation_id);
	`)
	return err
}
