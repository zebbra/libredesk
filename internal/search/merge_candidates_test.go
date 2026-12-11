package search

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/search/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

func TestMergeCandidates(t *testing.T) {
	db := testutil.NewDB(t, "search_merge_candidates")
	lo := logf.New(logf.Opts{})
	manager, err := New(Opts{DB: db, Lo: &lo, I18n: testutil.NewI18n(t), FilterLocation: func() string { return "UTC" }})
	if err != nil {
		t.Fatal(err)
	}
	var inbox, otherInbox, contact, status int
	db.QueryRow(`INSERT INTO inboxes (name, channel) VALUES ('Support', 'email') RETURNING id`).Scan(&inbox)
	db.QueryRow(`INSERT INTO inboxes (name, channel) VALUES ('Sales', 'email') RETURNING id`).Scan(&otherInbox)
	db.QueryRow(`INSERT INTO users (type, email, first_name, last_name) VALUES ('contact', 'anna@example.test', 'Anna', 'Muster') RETURNING id`).Scan(&contact)
	if err := db.QueryRow(`SELECT id FROM conversation_statuses LIMIT 1`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	insert := func(inboxID int, subject, at string) (uuid, ref string) {
		t.Helper()
		if err := db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, subject, last_message_at) VALUES ($1, $2, $3, $4, $5::timestamptz) RETURNING uuid, reference_number`,
			contact, inboxID, status, subject, at).Scan(&uuid, &ref); err != nil {
			t.Fatal(err)
		}
		return
	}
	source, _ := insert(inbox, "Printer broken", "2026-01-05T00:00:00Z")
	invoice, invoiceRef := insert(inbox, "Invoice 2026-01", "2026-01-02T00:00:00Z")
	insert(inbox, "Printer still broken", "2026-01-04T00:00:00Z")
	insert(otherInbox, "Printer offer", "2026-01-06T00:00:00Z")
	var stranger int
	db.QueryRow(`INSERT INTO users (type, email, first_name) VALUES ('contact', 'bob@example.test', 'Bob') RETURNING id`).Scan(&stranger)
	if _, err := db.Exec(`INSERT INTO conversations (contact_id, inbox_id, status_id, subject, last_message_at) VALUES ($1, $2, $3, 'Newest of another contact', '2026-01-09T00:00:00Z')`, stranger, inbox, status); err != nil {
		t.Fatal(err)
	}

	all := models.ReadScope{Read: true, ReadAll: true}
	subjects := func(term string, scope models.ReadScope) []string {
		t.Helper()
		results, err := manager.MergeCandidates(term, inbox, source, scope)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range results {
			out = append(out, r.Subject.String)
		}
		return out
	}
	assertSubjects := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}

	// Same inbox only, never the source itself; the source's contact first, then the newest.
	assertSubjects(subjects("printer", all), "Printer still broken")
	assertSubjects(subjects("", all), "Printer still broken", "Invoice 2026-01", "Newest of another contact")
	assertSubjects(subjects("#"+invoiceRef, all), "Invoice 2026-01")
	assertSubjects(subjects("anna@", all), "Printer still broken", "Invoice 2026-01")
	assertSubjects(subjects("anna muster", all), "Printer still broken", "Invoice 2026-01")
	assertSubjects(subjects("100%", all))
	// Without read access nothing is returned.
	assertSubjects(subjects("", models.ReadScope{}))

	// Link candidates come from all inboxes, without the source and the conversations already linked to it.
	if _, err := db.Exec(`INSERT INTO conversation_links (conversation_id, linked_conversation_id, link_type)
		SELECT (SELECT id FROM conversations WHERE uuid = $1), (SELECT id FROM conversations WHERE uuid = $2), 'related'`, invoice, source); err != nil {
		t.Fatal(err)
	}
	linkSubjects := func(term string) []string {
		t.Helper()
		results, err := manager.LinkCandidates(term, source, all)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range results {
			out = append(out, r.Subject.String)
		}
		return out
	}
	assertSubjects(linkSubjects("printer"), "Printer offer", "Printer still broken")
	assertSubjects(linkSubjects(""), "Printer offer", "Printer still broken", "Newest of another contact")
	assertSubjects(linkSubjects("#"+invoiceRef))
}
