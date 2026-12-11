package conversation

import (
	"encoding/json"

	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// MergeConversations moves every message of the source conversation into the target, links the two and closes the source.
// Incoming email threads by message source IDs, so later replies to the source's mails land in the target.
func (m *Manager) MergeConversations(sourceUUID, targetUUID string, actor umodels.User) error {
	if sourceUUID == targetUUID {
		return envelope.NewError(envelope.InputError, "a conversation cannot be merged into itself", nil)
	}
	source, err := m.GetConversation(0, sourceUUID, "")
	if err != nil {
		return err
	}
	target, err := m.GetConversation(0, targetUUID, "")
	if err != nil {
		return err
	}
	if source.InboxID != target.InboxID {
		return envelope.NewError(envelope.InputError, "only conversations of the same inbox can be merged", nil)
	}

	m.lo.Info("merging conversations", "source_uuid", sourceUUID, "target_uuid", targetUUID, "actor_id", actor.ID)

	moved, err := m.mergeMessages(source.ID, target.ID, actor.ID)
	if err != nil {
		return err
	}

	m.insertLinkActivity(models.ActivityMergedInto, source.UUID, target, actor)
	m.insertLinkActivity(models.ActivityMergedFrom, target.UUID, source, actor)
	if source.Status.String != models.StatusClosed {
		if err := m.UpdateConversationStatus(source.UUID, 0, models.StatusClosed, "", actor); err != nil {
			m.lo.Error("error closing merged conversation", "uuid", source.UUID, "error", err)
		}
	}
	if err := m.slaStore.EvaluateConversationSLA(target.ID); err != nil {
		m.lo.Error("error evaluating SLA after merge", "uuid", target.UUID, "error", err)
	}
	m.BroadcastConversationUpdate(target.UUID, map[string]any{"merged_from": source.UUID})
	m.BroadcastConversationUpdate(source.UUID, map[string]any{"merged_into": map[string]any{
		"uuid":             target.UUID,
		"reference_number": target.ReferenceNumber,
		"subject":          target.Subject.String,
	}})
	m.lo.Info("merged conversations", "source_uuid", sourceUUID, "target_uuid", targetUUID, "messages_moved", moved)
	return nil
}

// mergeMessages moves every message, participant and tag of the source into the target and links the two, in one transaction.
// Moved messages record the source in their meta.
func (m *Manager) mergeMessages(sourceID, targetID, actorID int) (int, error) {
	tx, err := m.db.Beginx()
	if err != nil {
		m.lo.Error("error beginning merge transaction", "error", err)
		return 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	if _, err := tx.Stmtx(m.q.TagMergedMessages).Exec(sourceID); err != nil {
		m.lo.Error("error tagging messages for merge", "error", err)
		return 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	var moved int
	if err := tx.Stmtx(m.q.MoveConversationMessages).Get(&moved, sourceID, targetID, pq.Array([]int64{})); err != nil {
		m.lo.Error("error moving messages for merge", "error", err)
		return 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	for _, stmt := range []txStmt{
		{m.q.CopyConversationParticipants, []any{sourceID, targetID}},
		{m.q.CopyConversationTags, []any{sourceID, targetID}},
		{m.q.RefreshConversationLastMessage, []any{targetID}},
		{m.q.RefreshConversationLastMessage, []any{sourceID}},
		{m.q.InsertConversationLink, []any{sourceID, targetID, models.LinkTypeMerged, actorID}},
	} {
		if _, err := tx.Stmtx(stmt.stmt).Exec(stmt.args...); err != nil {
			m.lo.Error("error merging conversations", "error", err)
			return 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	}
	if err := tx.Commit(); err != nil {
		m.lo.Error("error committing merge", "error", err)
		return 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return moved, nil
}

// GetConversationLinks returns the conversations linked to the given one.
func (m *Manager) GetConversationLinks(conversationID int) ([]models.ConversationLink, error) {
	links := make([]models.ConversationLink, 0)
	if err := m.q.GetConversationLinks.Select(&links, conversationID); err != nil {
		m.lo.Error("error fetching conversation links", "error", err)
		return links, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return links, nil
}

// GetMergedInto returns the conversation the given one was merged into, or nil if it was not merged.
func (m *Manager) GetMergedInto(conversationID int) (*models.ConversationLink, error) {
	links, err := m.GetConversationLinks(conversationID)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		if l.LinkType == models.LinkTypeMerged && l.Outgoing {
			return &l, nil
		}
	}
	return nil, nil
}

// GetMergedMessages returns the messages merged out of the given conversation, oldest first.
// Conversations merged before their messages' origin was recorded return none.
func (m *Manager) GetMergedMessages(conversationID int) ([]models.Message, error) {
	messages := make([]models.Message, 0)
	if err := m.q.GetMergedMessages.Select(&messages, conversationID); err != nil {
		m.lo.Error("error fetching merged messages", "conversation_id", conversationID, "error", err)
		return messages, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return messages, nil
}

// LookupConversation finds a conversation by UUID or by reference number, with or without a leading '#'.
func (m *Manager) LookupConversation(key string) (models.Conversation, error) {
	if len(key) == 36 {
		if c, err := m.GetConversation(0, key, ""); err == nil {
			return c, nil
		}
	}
	if len(key) > 0 && key[0] == '#' {
		key = key[1:]
	}
	return m.GetConversation(0, "", key)
}

// insertLinkActivity records an activity that points at another conversation, so the UI can render a link to it.
func (m *Manager) insertLinkActivity(activityType, conversationUUID string, other models.Conversation, actor umodels.User) {
	content, err := m.getMessageActivityContent(activityType, other.ReferenceNumber, actor.FullName())
	if err != nil {
		m.lo.Error("error generating link activity content", "error", err)
		return
	}
	meta, _ := json.Marshal(map[string]string{
		"activity_type":               activityType,
		"linked_conversation_uuid":    other.UUID,
		"linked_conversation_ref":     other.ReferenceNumber,
		"linked_conversation_subject": other.Subject.String,
	})
	message := models.Message{
		Type:             models.MessageActivity,
		Status:           models.MessageStatusSent,
		Content:          content,
		ContentType:      models.ContentTypeText,
		ConversationUUID: conversationUUID,
		Private:          true,
		SenderID:         actor.ID,
		SenderType:       models.SenderTypeAgent,
		Meta:             meta,
	}
	if err := m.InsertMessage(&message); err != nil {
		m.lo.Error("error inserting link activity", "conversation_uuid", conversationUUID, "error", err)
	}
}

// txStmt is a prepared statement with its arguments, run in a transaction.
type txStmt struct {
	stmt *sqlx.Stmt
	args []any
}
