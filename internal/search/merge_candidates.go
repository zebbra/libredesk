package search

import (
	"fmt"
	"strings"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	models "github.com/abhinavxd/libredesk/internal/search/models"
)

const maxMergeCandidates = 20

// MergeCandidates returns conversations of an inbox, other than excludeUUID, that match the term
// by reference number, subject or contact. Those of the source's contact come first, then the newest.
func (s *Manager) MergeCandidates(term string, inboxID int, excludeUUID string, scope models.ReadScope) ([]models.ConversationResult, error) {
	term = strings.TrimPrefix(strings.TrimSpace(term), "#")
	args := append([]any{term}, scopeArgs(scope)...)
	args = append(args, dbutil.ContainsPattern(term), inboxID, excludeUUID, maxMergeCandidates)
	orderBy := "(conversations.reference_number = $1) DESC, " +
		"(conversations.contact_id = (SELECT src.contact_id FROM conversations src WHERE src.uuid = $12::uuid)) DESC, " +
		"conversations.last_message_at DESC NULLS LAST, conversations.id DESC"
	sql := fmt.Sprintf(s.q.SearchConversations, s.q.MergeCandidates, orderBy)
	results := make([]models.ConversationResult, 0)
	if err := s.db.Select(&results, sql, args...); err != nil {
		s.lo.Error("error searching merge candidates", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, s.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return results, nil
}
