package main

import (
	"strings"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	smodels "github.com/abhinavxd/libredesk/internal/search/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/zerodha/fastglue"
)

// conversationTargetRequest names another conversation by UUID or reference number.
type conversationTargetRequest struct {
	Target string `json:"target"`
}

// resolveTargetConversation looks up the conversation a request names and checks the agent may access it.
func resolveTargetConversation(r *fastglue.Request, app *App, user umodels.User) (string, error) {
	var req conversationTargetRequest
	if err := r.Decode(&req, "json"); err != nil {
		return "", envelope.NewError(envelope.InputError, app.i18n.T("errors.parsingRequest"), nil)
	}
	target := strings.TrimSpace(req.Target)
	if target == "" {
		return "", envelope.NewError(envelope.InputError, "target conversation is required", nil)
	}
	conv, err := app.conversation.LookupConversation(target)
	if err != nil {
		return "", err
	}
	if _, err := enforceConversationAccess(app, conv.UUID, user); err != nil {
		return "", err
	}
	return conv.UUID, nil
}

// handleMergeConversation merges the conversation in the path into the target conversation.
func handleMergeConversation(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		uuid  = r.RequestCtx.UserValue("uuid").(string)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if _, err := enforceConversationAccess(app, uuid, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	targetUUID, err := resolveTargetConversation(r, app, user)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := app.conversation.MergeConversations(uuid, targetUUID, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]string{"uuid": targetUUID})
}

// handleGetConversationLinks returns the conversations linked to a conversation.
func handleGetConversationLinks(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		uuid  = r.RequestCtx.UserValue("uuid").(string)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	conv, err := enforceConversationAccess(app, uuid, user)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	links, err := app.conversation.GetConversationLinks(conv.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(links)
}

// handleGetMergeCandidates returns conversations of the same inbox the conversation in the path can be merged into,
// searched by reference number, subject or contact with the query parameter q.
func handleGetMergeCandidates(r *fastglue.Request) error {
	return sendConversationCandidates(r, func(app *App, term string, conv *cmodels.Conversation, scope smodels.ReadScope) ([]smodels.ConversationResult, error) {
		return app.search.MergeCandidates(term, conv.InboxID, conv.UUID, scope)
	})
}

// handleGetLinkCandidates returns conversations of any inbox that can be linked to the conversation in the path,
// searched like handleGetMergeCandidates.
func handleGetLinkCandidates(r *fastglue.Request) error {
	return sendConversationCandidates(r, func(app *App, term string, conv *cmodels.Conversation, scope smodels.ReadScope) ([]smodels.ConversationResult, error) {
		return app.search.LinkCandidates(term, conv.UUID, scope)
	})
}

// sendConversationCandidates checks access to the conversation in the path and sends the candidates find returns for it.
func sendConversationCandidates(r *fastglue.Request, find func(*App, string, *cmodels.Conversation, smodels.ReadScope) ([]smodels.ConversationResult, error)) error {
	var (
		app   = r.Context.(*App)
		uuid  = r.RequestCtx.UserValue("uuid").(string)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
		term  = string(r.RequestCtx.QueryArgs().Peek("q"))
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	conv, err := enforceConversationAccess(app, uuid, user)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	scope, err := readScope(app, user.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	results, err := find(app, term, conv, scope)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(results)
}

// handleGetMergedMessages returns the former messages of a conversation that was merged into another, read-only.
func handleGetMergedMessages(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		uuid  = r.RequestCtx.UserValue("uuid").(string)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	messages, err := getMergedMessages(app, uuid, user)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	rootURL, _ := app.setting.GetAppRootURL()
	app.conversation.RenderMessagesArticleReferences(messages)
	for i := range messages {
		app.conversation.SignAttachmentURLs(messages[i].Attachments)
		resolveQuotedCIDs(app, &messages[i])
		resolveAttachmentCIDs(&messages[i], rootURL)
	}
	app.conversation.ProcessCSATStatus(messages)
	if r.RequestCtx.UserValue("auth_method") != authMethodAPIKey {
		for i := range messages {
			if messages[i].HasCSAT() {
				messages[i].StripCSATUUID()
			}
		}
	}
	return r.SendEnvelope(messages)
}

// getMergedMessages returns the messages merged out of a conversation the user may read, wherever they are now.
func getMergedMessages(app *App, uuid string, user umodels.User) ([]cmodels.Message, error) {
	conv, err := enforceConversationAccess(app, uuid, user)
	if err != nil {
		return nil, err
	}
	return app.conversation.GetMergedMessages(conv.ID)
}
