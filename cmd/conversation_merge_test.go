package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/abhinavxd/libredesk/internal/authz"
	authzmodels "github.com/abhinavxd/libredesk/internal/authz/models"
	"github.com/abhinavxd/libredesk/internal/conversation"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/knadh/go-i18n"
	"github.com/lib/pq"
	"github.com/zerodha/logf"
)

func TestGetMergedMessagesChecksSourceAccess(t *testing.T) {
	db := testutil.NewDB(t, "cmd_merged_messages")
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	raw, err := os.ReadFile(filepath.Join("..", "i18n", "en-US.json"))
	if err != nil {
		t.Fatal(err)
	}
	lang, err := i18n.New(raw)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := authz.NewEnforcer(&lo, lang)
	if err != nil {
		t.Fatal(err)
	}
	conv, err := conversation.New(nil, lang, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, conversation.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{lo: &lo, i18n: lang, authz: enforcer, conversation: conv}

	var contact, sourceAgent, targetAgent, inbox, status, source, target int
	for _, q := range []struct {
		dst *int
		sql string
	}{
		{&contact, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Contact', '') RETURNING id`},
		{&sourceAgent, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'source@example.test', 'Source', '') RETURNING id`},
		{&targetAgent, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'target@example.test', 'Target', '') RETURNING id`},
		{&inbox, `INSERT INTO inboxes (channel, name) VALUES ('email', 'merge') RETURNING id`},
		{&status, `SELECT id FROM conversation_statuses WHERE category = 'open' LIMIT 1`},
	} {
		if err := db.Get(q.dst, q.sql); err != nil {
			t.Fatal(err)
		}
	}
	insertConv := func(assignee int) int {
		var id int
		if err := db.Get(&id, `INSERT INTO conversations (contact_id, inbox_id, status_id, assigned_user_id) VALUES ($1, $2, $3, $4) RETURNING id`, contact, inbox, status, assignee); err != nil {
			t.Fatal(err)
		}
		return id
	}
	source = insertConv(sourceAgent)
	target = insertConv(targetAgent)
	if _, err := db.Exec(`
		INSERT INTO conversation_messages (type, status, conversation_id, content, text_content, content_type, sender_id, sender_type, private, meta)
		VALUES ('incoming', 'received', $2, 'moved', 'moved', 'text', $3, 'contact', false, jsonb_build_object('merged_from_conversation_id', $1::int))`, source, target, contact); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO conversation_links (conversation_id, linked_conversation_id, link_type) VALUES ($1, $2, 'merged')`, source, target); err != nil {
		t.Fatal(err)
	}
	var sourceUUID string
	if err := db.Get(&sourceUUID, `SELECT uuid FROM conversations WHERE id = $1`, source); err != nil {
		t.Fatal(err)
	}

	assigned := pq.StringArray{authzmodels.PermConversationsRead, authzmodels.PermConversationsReadAssigned}
	for _, tt := range []struct {
		name    string
		user    umodels.User
		allowed bool
	}{
		{"assignee of the source", umodels.User{ID: sourceAgent, Permissions: assigned}, true},
		{"assignee of the target only", umodels.User{ID: targetAgent, Permissions: assigned}, false},
		{"read all", umodels.User{ID: targetAgent, Permissions: pq.StringArray{authzmodels.PermConversationsRead, authzmodels.PermConversationsReadAll}}, true},
		{"no read permission", umodels.User{ID: sourceAgent, Permissions: pq.StringArray{authzmodels.PermConversationsReadAssigned}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			messages, err := getMergedMessages(app, sourceUUID, tt.user)
			if !tt.allowed {
				var e envelope.Error
				if !errors.As(err, &e) || e.ErrorType != envelope.PermissionError {
					t.Fatalf("got %v, want a permission error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) != 1 || messages[0].Content != "moved" {
				t.Fatalf("got %+v, want the moved message", messages)
			}
		})
	}
}
