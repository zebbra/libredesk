package conversation

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

func seedMergeTest(t *testing.T, db *sqlx.DB) (contactID, agentID, inboxID, statusID int) {
	t.Helper()
	if err := db.QueryRow(`INSERT INTO users (type, email, first_name) VALUES ('contact', 'merge-contact@example.test', 'Contact') RETURNING id`).Scan(&contactID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (type, email, first_name) VALUES ('agent', 'merge-agent@example.test', 'Agent') RETURNING id`).Scan(&agentID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO inboxes (channel, name) VALUES ('email', 'merge') RETURNING id`).Scan(&inboxID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM conversation_statuses WHERE category = 'open' LIMIT 1`).Scan(&statusID); err != nil {
		t.Fatal(err)
	}
	return
}

func insertMergeConversation(t *testing.T, db *sqlx.DB, contactID, inboxID, statusID int, subject string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, subject) VALUES ($1, $2, $3, $4) RETURNING id`, contactID, inboxID, statusID, subject).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertMergeMessage(t *testing.T, db *sqlx.DB, conversationID, senderID int, senderType, msgType, content, sourceID, at string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(`
		INSERT INTO conversation_messages ("type", status, conversation_id, content, text_content, content_type, sender_id, sender_type, private, source_id, created_at, meta)
		VALUES ($1, 'received', $2, $3, $3, 'text', $4, $5, false, NULLIF($6, ''), $7::timestamptz, '{}')
		RETURNING id`, msgType, conversationID, content, senderID, senderType, sourceID, at).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMergeAndSplitQueries(t *testing.T) {
	db := testutil.NewDB(t, "merge_split")
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, db, efs); err != nil {
		t.Fatalf("preparing conversation queries: %v", err)
	}
	contactID, agentID, inboxID, statusID := seedMergeTest(t, db)
	source := insertMergeConversation(t, db, contactID, inboxID, statusID, "first mail")
	target := insertMergeConversation(t, db, contactID, inboxID, statusID, "second mail")

	insertMergeMessage(t, db, source, contactID, "contact", "incoming", "source one", "<s1@example.test>", "2026-01-01T10:00:00Z")
	sourceLatest := insertMergeMessage(t, db, source, contactID, "contact", "incoming", "source two", "<s2@example.test>", "2026-01-03T10:00:00Z")
	insertMergeMessage(t, db, target, contactID, "contact", "incoming", "target one", "<t1@example.test>", "2026-01-02T10:00:00Z")
	if _, err := db.Exec(`INSERT INTO conversation_participants (user_id, conversation_id) VALUES ($1, $2), ($1, $3)`, agentID, source, target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO conversation_mentions (conversation_id, message_id, mentioned_user_id, mentioned_by_user_id) VALUES ($1, $2, $3, $3)`, source, sourceLatest, agentID); err != nil {
		t.Fatal(err)
	}

	// Merge: every source message moves, participants are copied without duplicates, the last message follows.
	var moved int
	if err := q.MoveConversationMessages.Get(&moved, source, target, pq.Array([]int64{})); err != nil {
		t.Fatal(err)
	}
	if moved != 2 {
		t.Fatalf("moved %d messages, want 2", moved)
	}
	for _, stmt := range []*sqlx.Stmt{q.CopyConversationParticipants, q.CopyConversationTags} {
		if _, err := stmt.Exec(source, target); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int{target, source} {
		if _, err := q.RefreshConversationLastMessage.Exec(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.InsertConversationLink.Exec(source, target, models.LinkTypeMerged, agentID); err != nil {
		t.Fatal(err)
	}

	var count int
	db.Get(&count, `SELECT COUNT(*) FROM conversation_messages WHERE conversation_id = $1`, target)
	if count != 3 {
		t.Fatalf("target has %d messages, want 3", count)
	}
	db.Get(&count, `SELECT COUNT(*) FROM conversation_participants WHERE conversation_id = $1`, target)
	if count != 1 {
		t.Fatalf("target has %d participants, want 1", count)
	}
	db.Get(&count, `SELECT COUNT(*) FROM conversation_mentions WHERE conversation_id = $1`, target)
	if count != 1 {
		t.Fatalf("mention did not follow its message")
	}
	var lastMessage string
	db.Get(&lastMessage, `SELECT last_message FROM conversations WHERE id = $1`, target)
	if lastMessage != "source two" {
		t.Fatalf("target last message %q, want %q", lastMessage, "source two")
	}

	// A reply to a mail of the merged conversation threads into the target.
	var threaded int
	if err := q.MessageExistsBySourceID.QueryRow(pq.Array([]string{"<s1@example.test>"})).Scan(&threaded); err != nil {
		t.Fatal(err)
	}
	if threaded != target {
		t.Fatalf("reply threads into %d, want target %d", threaded, target)
	}

	// Links read from both ends, with direction.
	var links []models.ConversationLink
	if err := q.GetConversationLinks.Select(&links, source); err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || !links[0].Outgoing || links[0].LinkType != models.LinkTypeMerged {
		t.Fatalf("source links %+v", links)
	}
	links = nil
	if err := q.GetConversationLinks.Select(&links, target); err != nil {
		t.Fatal(err)
	}
	if len(links) != 1 || links[0].Outgoing {
		t.Fatalf("target links %+v", links)
	}

	// A second link between the same pair, in either direction, is ignored.
	res, err := q.InsertConversationLink.Exec(target, source, models.LinkTypeRelated, agentID)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 0 {
		t.Fatalf("duplicate link inserted")
	}

	// Split: only the named message moves.
	split := insertMergeConversation(t, db, contactID, inboxID, statusID, "second mail")
	if err := q.MoveConversationMessages.Get(&moved, target, split, pq.Array([]int64{int64(sourceLatest)})); err != nil {
		t.Fatal(err)
	}
	if moved != 1 {
		t.Fatalf("split moved %d messages, want 1", moved)
	}
	for _, id := range []int{split, target} {
		if _, err := q.RefreshConversationLastMessage.Exec(id); err != nil {
			t.Fatal(err)
		}
	}
	db.Get(&lastMessage, `SELECT last_message FROM conversations WHERE id = $1`, target)
	if lastMessage != "target one" {
		t.Fatalf("target last message after split %q, want %q", lastMessage, "target one")
	}
	if err := q.MessageExistsBySourceID.QueryRow(pq.Array([]string{"<s2@example.test>"})).Scan(&threaded); err != nil {
		t.Fatal(err)
	}
	if threaded != split {
		t.Fatalf("reply to split mail threads into %d, want %d", threaded, split)
	}

	// Unlink removes the link from both ends.
	if _, err := q.DeleteConversationLink.Exec(target, source); err != nil {
		t.Fatal(err)
	}
	db.Get(&count, `SELECT COUNT(*) FROM conversation_links`)
	if count != 0 {
		t.Fatalf("%d links left after unlink", count)
	}
}
