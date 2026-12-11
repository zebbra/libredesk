package conversation

import (
	"slices"
	"strconv"
	"testing"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/zerodha/logf"
)

func seedMergeTest(t *testing.T, db *sqlx.DB) (contactID, agentID, inboxID, statusID int) {
	t.Helper()
	if err := db.QueryRow(`INSERT INTO users (type, email, first_name, last_name) VALUES ('contact', 'merge-contact@example.test', 'Contact', '') RETURNING id`).Scan(&contactID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'merge-agent@example.test', 'Agent', '') RETURNING id`).Scan(&agentID); err != nil {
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

func TestMergeRecordsMessageOrigin(t *testing.T) {
	db := testutil.NewDB(t, "merge_origin")
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	m := &Manager{lo: &lo, db: db, i18n: testutil.NewI18n(t)}
	if err := dbutil.ScanSQLFile("queries.sql", &m.q, db, efs); err != nil {
		t.Fatalf("preparing conversation queries: %v", err)
	}
	contactID, agentID, inboxID, statusID := seedMergeTest(t, db)
	a := insertMergeConversation(t, db, contactID, inboxID, statusID, "a")
	b := insertMergeConversation(t, db, contactID, inboxID, statusID, "b")
	c := insertMergeConversation(t, db, contactID, inboxID, statusID, "c")
	aMsg := insertMergeMessage(t, db, a, contactID, "contact", "incoming", "from a", "<a@example.test>", "2026-01-01T10:00:00Z")
	bMsg := insertMergeMessage(t, db, b, contactID, "contact", "incoming", "from b", "<b@example.test>", "2026-01-02T10:00:00Z")
	cMsg := insertMergeMessage(t, db, c, contactID, "contact", "incoming", "from c", "<c@example.test>", "2026-01-03T10:00:00Z")

	origin := func(id int) string {
		t.Helper()
		var v string
		if err := db.Get(&v, `SELECT COALESCE(meta->>'merged_from_conversation_id', '') FROM conversation_messages WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		return v
	}
	mergedIDs := func(conversationID int) []int {
		t.Helper()
		msgs, err := m.GetMergedMessages(conversationID)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]int, 0, len(msgs))
		for _, msg := range msgs {
			ids = append(ids, msg.ID)
		}
		return ids
	}

	if _, err := m.mergeMessages(a, b, agentID); err != nil {
		t.Fatal(err)
	}
	var aRef, aUUID string
	db.QueryRow(`SELECT reference_number, uuid FROM conversations WHERE id = $1`, a).Scan(&aRef, &aUUID)
	var meta struct {
		ID   int    `db:"id"`
		UUID string `db:"uuid"`
		Ref  string `db:"ref"`
	}
	if err := db.Get(&meta, `SELECT (meta->>'merged_from_conversation_id')::int AS id, meta->>'merged_from_conversation_uuid' AS uuid, meta->>'merged_from_reference_number' AS ref FROM conversation_messages WHERE id = $1`, aMsg); err != nil {
		t.Fatal(err)
	}
	if meta.ID != a || meta.UUID != aUUID || meta.Ref != aRef {
		t.Fatalf("merged message meta %+v, want id %d uuid %s ref %s", meta, a, aUUID, aRef)
	}
	if origin(bMsg) != "" {
		t.Fatalf("target's own message got an origin")
	}

	into, err := m.GetMergedInto(a)
	if err != nil {
		t.Fatal(err)
	}
	var bUUID string
	db.Get(&bUUID, `SELECT uuid FROM conversations WHERE id = $1`, b)
	if into == nil || into.UUID != bUUID || into.Subject != "b" || into.ReferenceNumber == "" {
		t.Fatalf("merged_into of the source %+v, want conversation b", into)
	}
	if into, _ := m.GetMergedInto(b); into != nil {
		t.Fatalf("target has merged_into %+v", into)
	}

	msgs, err := m.GetMergedMessages(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].ID != aMsg || msgs[0].ConversationUUID != bUUID {
		t.Fatalf("merged messages of the source %+v, want the moved message in the target", msgs)
	}

	// Merged again: messages keep their first origin, and each source still finds its own.
	if _, err := m.mergeMessages(b, c, agentID); err != nil {
		t.Fatal(err)
	}
	if got := origin(aMsg); got != strconv.Itoa(a) {
		t.Fatalf("message merged twice has origin %s, want %d", got, a)
	}
	if got := origin(bMsg); got != strconv.Itoa(b) {
		t.Fatalf("message of the second source has origin %s, want %d", got, b)
	}
	if got := mergedIDs(a); !slices.Equal(got, []int{aMsg}) {
		t.Fatalf("merged messages of a %v, want [%d]", got, aMsg)
	}
	if got := mergedIDs(b); !slices.Equal(got, []int{bMsg}) {
		t.Fatalf("merged messages of b %v, want [%d]", got, bMsg)
	}
	if got := mergedIDs(c); len(got) != 0 || origin(cMsg) != "" {
		t.Fatalf("conversation that was never merged has merged messages %v", got)
	}

	// A conversation merged before origins were recorded has no merged messages.
	old := insertMergeConversation(t, db, contactID, inboxID, statusID, "old")
	oldMsg := insertMergeMessage(t, db, old, contactID, "contact", "incoming", "old", "<old@example.test>", "2026-01-04T10:00:00Z")
	if err := m.q.MoveConversationMessages.Get(new(int), old, c, pq.Array([]int64{int64(oldMsg)})); err != nil {
		t.Fatal(err)
	}
	if _, err := m.q.InsertConversationLink.Exec(old, c, models.LinkTypeMerged, agentID); err != nil {
		t.Fatal(err)
	}
	if got := mergedIDs(old); len(got) != 0 {
		t.Fatalf("merged messages without a recorded origin %v", got)
	}
	if into, _ := m.GetMergedInto(old); into == nil {
		t.Fatalf("old merge has no merged_into")
	}
}
