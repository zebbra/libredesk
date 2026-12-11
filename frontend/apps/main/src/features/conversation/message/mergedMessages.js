// The conversation a message was merged out of, unless that is the conversation being viewed.
export function mergedFrom (message, conversationUUID) {
  const uuid = message?.meta?.merged_from_conversation_uuid
  if (!uuid || uuid === conversationUUID) return null
  return { uuid, referenceNumber: message.meta.merged_from_reference_number }
}

// Puts a merged conversation's former messages, marked read-only, before its own messages.
export function withFormerMessages (former, messages) {
  if (!former?.length) return messages
  return [...former.map(message => ({ ...message, former: true })), ...messages]
}

// Messages only group with messages of the same origin.
export function sameMergeOrigin (a, b) {
  return Boolean(a.former) === Boolean(b.former) &&
    a.meta?.merged_from_conversation_uuid === b.meta?.merged_from_conversation_uuid
}
