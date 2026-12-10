package main

import (
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/zerodha/fastglue"
)

// handleSplitMessage moves a message into a new conversation.
func handleSplitMessage(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		cuuid = r.RequestCtx.UserValue("cuuid").(string)
		uuid  = r.RequestCtx.UserValue("uuid").(string)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if _, err := enforceConversationAccess(app, cuuid, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	newUUID, err := app.conversation.SplitMessage(cuuid, uuid, user)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]string{"uuid": newUUID})
}

// handleLinkConversation marks the target conversation as related.
func handleLinkConversation(r *fastglue.Request) error {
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
	if _, err := app.conversation.LinkConversations(uuid, targetUUID, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}

// handleUnlinkConversation removes the link between two conversations.
func handleUnlinkConversation(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		uuid  = r.RequestCtx.UserValue("uuid").(string)
		other = r.RequestCtx.UserValue("other").(string)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	user, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if _, err := enforceConversationAccess(app, uuid, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := app.conversation.UnlinkConversations(uuid, other, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}
