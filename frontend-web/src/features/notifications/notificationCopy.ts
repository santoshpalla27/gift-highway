import { PRIORITY_META, STATUS_META } from '../../constants/status'
import type { FlatActivityEvent, NotificationEvent } from '../../services/notificationService'
import { formatDate, fmt12hrStr } from '../../utils/date'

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
  if (event.type === 'assignees_changed' && isAssignedToYou(event, userId)) {
    return 'Assigned to you'
  }
  return EVENT_ACTIONS[event.type] ?? 'Order updated'
}

export function notificationOrderReference(order: Pick<FlatActivityEvent, 'order_number' | 'order_title'>): string {
  return order.order_number > 0 ? `Order #${order.order_number}` : order.order_title || 'Order'
}

function newOrderDescription(event: NotificationEvent): string {
  const description = event.payload?.order_description
  return typeof description === 'string' && description.trim()
    ? description
    : 'New order created'
}

function statusChangeSummary(event: NotificationEvent): string {
  const status = event.payload?.to
  const label = typeof status === 'string' ? STATUS_META[status]?.label : undefined
  const actor = event.actor_name?.trim() || 'A team member'
  return label ? `${actor} changed status to ${label}` : `${actor} changed the status`
}

function textPreview(text: unknown): string {
  return String(text ?? '')
    .replace(/^\[reply:[^\]]+\]\s*/, '')
    .replace(/@\[([^\]]+)\]/g, '@$1')
    .replace(/\[attachment:\d+:[^\]]+\]/g, '')
    .trim()
    .slice(0, 120)
}

export function notificationEventPreview(event: NotificationEvent, userId?: string): string {
  const p = event.payload ?? {}
  const actor = event.actor_name?.trim() || 'A team member'
  switch (event.type) {
    case 'order_created':
      return newOrderDescription(event)
    case 'status_changed':
      return statusChangeSummary(event)
    case 'assignees_changed': {
      if (isAssignedToYou(event, userId)) {
        return `${actor} assigned this order to you`
      }
      const changes: string[] = []
      if (Array.isArray(p.added_assignee_names) && p.added_assignee_names.length) {
        changes.push(`added ${p.added_assignee_names.join(', ')}`)
      }
      if (Array.isArray(p.removed_assignee_names) && p.removed_assignee_names.length) {
        changes.push(`removed ${p.removed_assignee_names.join(', ')}`)
      }
      return changes.length ? `${actor} ${changes.join(' and ')}` : `${actor} updated the assignees`
    }
    case 'due_date_changed': {
      if (!p.to) return 'Due date removed'
      const date = new Date(p.to + 'T00:00:00+05:30')
      if (Number.isNaN(date.getTime())) return 'The due date was updated'
      const time = typeof p.to_time === 'string' && /^\d{2}:\d{2}$/.test(p.to_time)
        ? ` at ${fmt12hrStr(p.to_time)}`
        : ''
      return `Due ${formatDate(date)}${time}`
    }
    case 'priority_changed': {
      const from = PRIORITY_META[p.from]?.label
      const to = PRIORITY_META[p.to]?.label
      if (!to) return 'The priority was updated'
      return from ? `${from} → ${to}` : `Priority changed to ${to}`
    }
    case 'comment_added': {
      const text = textPreview(p.text)
      return text ? `${actor}: ${text}` : `${actor} left a comment`
    }
    case 'user_mentioned': {
      const text = textPreview(p.text)
      return text ? `${actor}: ${text}` : `${actor} mentioned you in a comment`
    }
    case 'attachment_added':
      return `${actor} added ${p.file_name || 'a file'}`
    case 'order_updated':
      return Array.isArray(p.changed_fields) && p.changed_fields.length
        ? `${actor} updated ${p.changed_fields.join(', ')}`
        : `${actor} updated the order details`
    case 'customer_message': {
      const customer = p.customer_name || 'Customer'
      const text = textPreview(p.text)
      return text ? `${customer}: ${text}` : `${customer} sent a message`
    }
    case 'customer_attachment':
      return `${p.customer_name || 'Customer'} uploaded ${p.file_name || 'a file'}`
    case 'staff_portal_reply': {
      const text = textPreview(p.text)
      return text ? `${actor}: ${text}` : `${actor} replied on this order`
    }
    default:
      return `${actor} updated the order`
  }
}
