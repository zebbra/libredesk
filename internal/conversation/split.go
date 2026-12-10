package conversation

import (
	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/lib/pq"
)

// SplitMessage moves one message of a conversation into a new conversation for the same contact and links the two.
// Replies to the moved mail thread into the new conversation.
func (m *Manager) SplitMessage(conversationUUID, messageUUID string, actor umodels.User) (string, error) {
	msg, err := m.GetMessage(messageUUID)
	if err != nil {
		return "", err
	}
	if msg.ConversationUUID != conversationUUID {
		return "", envelope.NewError(envelope.NotFoundError, m.i18n.Ts("globals.messages.notFound", "name", m.i18n.Ts("globals.terms.message")), nil)
	}
	if msg.Type == models.MessageActivity {
		return "", envelope.NewError(envelope.InputError, "activity messages cannot be split", nil)
	}
	conv, err := m.GetConversation(0, conversationUUID, "")
	if err != nil {
		return "", err
	}

	m.lo.Info("splitting message into new conversation", "conversation_uuid", conversationUUID, "message_uuid", messageUUID, "actor_id", actor.ID)

	newID, newUUID, err := m.CreateConversation(conv.ContactID, conv.InboxID, msg.TextContent, msg.CreatedAt, conv.Subject.String,
		false, /** append reference number to subject **/
		nil,   /** meta **/
		nil,   /** custom attributes **/
		0,     /** max conversations **/
		0,     /** rate limit window **/
	)
	if err != nil {
		m.lo.Error("error creating conversation for split", "error", err)
		return "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	tx, err := m.db.Beginx()
	if err != nil {
		m.lo.Error("error beginning split transaction", "error", err)
		return "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	var moved int
	if err := tx.Stmtx(m.q.MoveConversationMessages).Get(&moved, conv.ID, newID, pq.Array([]int64{int64(msg.ID)})); err != nil || moved != 1 {
		m.lo.Error("error moving message for split", "moved", moved, "error", err)
		return "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	for _, stmt := range []txStmt{
		{m.q.RefreshConversationLastMessage, []any{newID}},
		{m.q.RefreshConversationLastMessage, []any{conv.ID}},
		{m.q.InsertConversationLink, []any{newID, conv.ID, models.LinkTypeSplit, actor.ID}},
	} {
		if _, err := tx.Stmtx(stmt.stmt).Exec(stmt.args...); err != nil {
			m.lo.Error("error splitting conversation", "error", err)
			return "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	}
	if err := tx.Commit(); err != nil {
		m.lo.Error("error committing split", "error", err)
		return "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	if conv.AssignedTeamID.Valid {
		if err := m.UpdateConversationTeamAssignee(newUUID, conv.AssignedTeamID.Int, actor); err != nil {
			m.lo.Error("error assigning team to split conversation", "uuid", newUUID, "error", err)
		}
	}
	newConv, err := m.GetConversation(newID, "", "")
	if err != nil {
		return newUUID, nil
	}
	m.insertLinkActivity(models.ActivitySplitTo, conv.UUID, newConv, actor)
	m.insertLinkActivity(models.ActivitySplitFrom, newUUID, conv, actor)
	if err := m.slaStore.EvaluateConversationSLA(newID); err != nil {
		m.lo.Error("error evaluating SLA after split", "uuid", newUUID, "error", err)
	}
	m.BroadcastMessageUpdate(conv.UUID, messageUUID, map[string]any{"split_to": newUUID})
	return newUUID, nil
}

// LinkConversations marks two conversations as related. The other conversation is looked up by UUID or reference number.
func (m *Manager) LinkConversations(conversationUUID, other string, actor umodels.User) (models.Conversation, error) {
	conv, err := m.GetConversation(0, conversationUUID, "")
	if err != nil {
		return models.Conversation{}, err
	}
	linked, err := m.LookupConversation(other)
	if err != nil {
		return models.Conversation{}, err
	}
	if linked.ID == conv.ID {
		return models.Conversation{}, envelope.NewError(envelope.InputError, "a conversation cannot be linked to itself", nil)
	}
	if _, err := m.q.InsertConversationLink.Exec(conv.ID, linked.ID, models.LinkTypeRelated, actor.ID); err != nil {
		m.lo.Error("error linking conversations", "error", err)
		return models.Conversation{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	m.insertLinkActivity(models.ActivityLinked, conv.UUID, linked, actor)
	m.insertLinkActivity(models.ActivityLinked, linked.UUID, conv, actor)
	return linked, nil
}

// UnlinkConversations removes any link between two conversations.
func (m *Manager) UnlinkConversations(conversationUUID, otherUUID string, actor umodels.User) error {
	conv, err := m.GetConversation(0, conversationUUID, "")
	if err != nil {
		return err
	}
	other, err := m.GetConversation(0, otherUUID, "")
	if err != nil {
		return err
	}
	res, err := m.q.DeleteConversationLink.Exec(conv.ID, other.ID)
	if err != nil {
		m.lo.Error("error unlinking conversations", "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		m.insertLinkActivity(models.ActivityUnlinked, conv.UUID, other, actor)
		m.insertLinkActivity(models.ActivityUnlinked, other.UUID, conv, actor)
	}
	return nil
}
