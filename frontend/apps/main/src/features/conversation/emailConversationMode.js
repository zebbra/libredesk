import { z } from 'zod'
import { validateEmail } from '@shared-ui/utils/string'
import { UserTypeAgent, UserTypeContact } from '@/constants/user'

export const EMAIL_MODE = { SEND: 'send', LOG: 'log' }

export const splitEmails = (value) =>
  (value || '')
    .split(',')
    .map((e) => e.trim())
    .filter(Boolean)

// Log only records a message received from the contact, so nothing about the outgoing email applies.
export const createEmailConversationSchema = ({ t, isEmailInbox, isLogOnly }) => {
  const emailListSchema = z
    .string()
    .refine((v) => isLogOnly() || splitEmails(v).every(validateEmail), {
      message: t('validation.invalidEmail')
    })
    .default('')

  return z.object({
    subject: z.string().min(1, t('validation.subjectCannotBeEmpty')),
    content: z.string().min(1, t('validation.messageCannotBeEmpty')),
    inbox_id: z.any().refine(isEmailInbox, { message: t('globals.messages.required') }),
    team_id: z.any().optional(),
    agent_id: z.any().optional(),
    send_from: z.string().optional(),
    contact_email: z.string().email(t('validation.invalidEmail')),
    cc: emailListSchema,
    bcc: emailListSchema,
    first_name: z.string().min(1, t('globals.messages.required')),
    last_name: z.string().optional()
  })
}

export const applyEmailMode = (values, logOnly) => {
  if (!logOnly) {
    return {
      ...values,
      cc: splitEmails(values.cc),
      bcc: splitEmails(values.bcc),
      initiator: UserTypeAgent
    }
  }
  const logged = { ...values, cc: [], bcc: [], initiator: UserTypeContact }
  delete logged.send_from
  return logged
}

export const pickLogInbox = (inboxIds, current, lastUsed) => {
  if (inboxIds.includes(current)) return current
  if (inboxIds.includes(lastUsed)) return lastUsed
  if (inboxIds.length === 1) return inboxIds[0]
  return current
}
