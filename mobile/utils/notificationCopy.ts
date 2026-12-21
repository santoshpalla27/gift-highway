import { PRIORITY_META, STATUS_META } from '../constants/theme'
import type { NotificationEvent } from '../services/notificationService'
import { fmt12hrStr } from './date'

const EVENT_ACTIONS: Record<string, string> = {
  order_created: 'New order',
  status_changed: 'Status changed',
  assignees_changed: 'Assignees changed',
  due_date_changed: 'Due date changed',
  priority_changed: 'Priority changed',
  order_updated: 'Details updated',
  comment_added: 'New comment',
  attachment_added: 'Attachment added',
  user_mentioned: 'Mentioned you',
  customer_message: 'Customer message',
  customer_attachment: 'Customer file',
  staff_portal_reply: 'Portal reply',
}

function isAssignedToYou(event: NotificationEvent, userId?: string): boolean {
  const addedAssignees = event.payload?.added_assignee_ids
  return Boolean(userId && Array.isArray(addedAssignees) && addedAssignees.includes(userId))
}

export function notificationEventAction(event: NotificationEvent, userId?: string): string {
  if (event.type === 'assignees_changed' && isAssignedToYou(event, userId)) return 'Assigned to you'
  return EVENT_ACTIONS[event.type] ?? 'Order updated'
}

function textPreview(text: unknown) {
  const cleaned = String(text ?? '').trim()
    .replace(/^\[reply:[^\]]+\]\s*/, '')
    .replace(/@\[([^\]]+)\]/g, '@$1')
    .replace(/\s+/g, ' ')
  const characters = Array.from(cleaned)
  return characters.length > 100 ? characters.slice(0, 99).join('') + '…' : cleaned
}

export function notificationPreview(event: NotificationEvent, userId?: string): string {
  const p = event.payload ?? {}
  const actor = event.actor_name?.trim() || 'A team member'
  switch (event.type) {
    case 'order_created':
      return typeof p.order_description === 'string' && p.order_description.trim()
        ? p.order_description
        : `${actor} created this order.`
    case 'comment_added': {
      const text = textPreview(p.text)
      return text ? `${actor}: ${text}` : `${actor} left a comment.`
    }
    case 'attachment_added':
      return `${actor} added ${p.file_name || 'a file'}.`
    case 'status_changed': {
      const from = STATUS_META[p.from]?.label
      const to = STATUS_META[p.to]?.label
      if (!to) return 'The status was updated.'
      return from ? `${from} → ${to}` : `Status changed to ${to}.`
    }
    case 'assignees_changed': {
      if (isAssignedToYou(event, userId)) return `${actor} assigned this order to you.`
      const changes: string[] = []
      if (Array.isArray(p.added_assignee_names) && p.added_assignee_names.length) changes.push(`added ${p.added_assignee_names.join(', ')}`)
      if (Array.isArray(p.removed_assignee_names) && p.removed_assignee_names.length) changes.push(`removed ${p.removed_assignee_names.join(', ')}`)
      return changes.length ? `${actor} ${changes.join(' and ')}.` : `${actor} updated the assignees.`
    }
    case 'due_date_changed': {
      if (!p.to) return 'Due date removed.'
      const date = new Date(p.to + 'T00:00:00+05:30')
      if (Number.isNaN(date.getTime())) return 'The due date was updated.'
      const label = date.toLocaleDateString('en-IN', { day: 'numeric', month: 'short', timeZone: 'Asia/Kolkata' })
      return `Due ${label}${p.to_time ? ' at ' + fmt12hrStr(p.to_time) : ''}.`
    }
    case 'priority_changed': {
      const from = PRIORITY_META[p.from]?.label
      const to = PRIORITY_META[p.to]?.label
      if (!to) return 'The priority was updated.'
      return from ? `${from} → ${to}` : `Priority changed to ${to}.`
    }
    case 'user_mentioned': {
      const text = textPreview(p.text)
      return `${actor} mentioned you${text ? ': ' + text : '.'}`
    }
    case 'order_updated':
      return Array.isArray(p.changed_fields) && p.changed_fields.length
        ? `${actor} updated ${p.changed_fields.join(', ')}.`
        : `${actor} updated the order details.`
    case 'customer_message':
      return `${p.customer_name ?? 'Customer'}: ${textPreview(p.text)}`
    case 'customer_attachment':
      return `${p.customer_name ?? 'Customer'} uploaded ${p.file_name ?? 'a file'}`
    case 'staff_portal_reply':
      return `${actor}: ${textPreview(p.text)}`
    default:
      return `${actor} updated the order.`
  }
}
