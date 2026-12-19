import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { orderService } from '../../../services/orderService'
import { purgeNotificationOrder } from '../../notifications/hooks/useNotifications'

type BulkOrderAction = 'archive' | 'restore' | 'delete'

interface Selection {
  scope: string
  action: BulkOrderAction
  orders: Map<string, number>
  review: string[] | null
}

interface OrderBatchIssue {
  id: string
  orderNumber?: number
  reason: string
  reference?: string
  needsOrderIdForLogs?: boolean
}

const FAILURE_REASONS: ReadonlyMap<string, string> = new Map([
  ['batch_timeout', 'The batch reached its time limit before this order was processed.'],
  ['order_timeout', 'This order did not finish before the request timed out.'],
  ['request_interrupted', 'The request ended before this order could be confirmed.'],
  ['database_busy', 'A conflicting database operation prevented this change.'],
  ['query_canceled', 'The database canceled the operation.'],
  ['server_error', 'The server could not complete this change. Check the backend log for details.'],
])

const INITIAL_ORDERS_PER_REQUEST = 20

const OPERATIONS = {
  archive: { run: orderService.bulkArchive, completed: 'moved to Trash', state: 'active' },
  restore: { run: orderService.bulkRestore, completed: 'restored', state: 'in Trash' },
  delete: { run: orderService.bulkPermanentDelete, completed: 'permanently deleted', state: 'in Trash' },
}

export function useBulkOrderAction({
  enabled, scope, orders,
}: {
  enabled: boolean
  scope: string
  orders: readonly { id: string; order_number: number }[]
}) {
  const queryClient = useQueryClient()
  const [selection, setSelection] = useState<Selection | null>(null)
  const [pending, setPending] = useState(false)
  const [progress, setProgress] = useState<{ processed: number; total: number; refreshing: boolean } | null>(null)
  const [message, setMessage] = useState('')
  const [issues, setIssues] = useState<OrderBatchIssue[]>([])
  const submitting = useRef(false)
  const current = enabled && selection?.scope === scope ? selection : null
  const visibleOrders = new Map(orders.map(order => [order.id, order.order_number]))
  const selectedCount = current?.orders.size ?? 0
  const selectedOnPage = orders.filter(order => current?.orders.has(order.id)).length

  useEffect(() => {
    setSelection(previous => previous && enabled && previous.scope === scope ? previous : null)
  }, [enabled, scope])

  function updateCurrent(update: (previous: Selection) => Selection | null) {
    setSelection(previous => previous?.scope === scope ? update(previous) : previous)
  }

  function toggle(id: string) {
    if (!current || submitting.current) return
    const orderNumber = visibleOrders.get(id)
    if (orderNumber === undefined) return
    updateCurrent(previous => {
      const selected = new Map(previous.orders)
      if (selected.has(id)) selected.delete(id)
      else selected.set(id, orderNumber)
      return { ...previous, orders: selected }
    })
  }

  async function confirm() {
    if (!current?.review?.length || submitting.current) return
    const requested = current.review
    submitting.current = true
    setPending(true)
    setProgress({ processed: 0, total: requested.length, refreshing: false })
    setMessage('')
    setIssues([])
    const remaining = new Set(requested)
    const details = new Map<string, OrderBatchIssue>()
    const operation = OPERATIONS[current.action]
    const permanentlyDeleting = current.action === 'delete'
    let succeeded = 0
    let skipped = 0
    let failed = 0
    const queue = [...requested]
    let batchSize = INITIAL_ORDERS_PER_REQUEST
    try {
      while (queue.length > 0) {
        const batch = queue.splice(0, batchSize)
        const awaiting = new Set(batch)
        const notStarted: string[] = []
        await operation.run(batch, (item, reference) => {
          if (!awaiting.delete(item.id)) return
          if (item.reason === 'batch_timeout' && batchSize > 1) {
            notStarted.push(item.id)
            return
          }
          if (item.status === 'failed') {
            failed += 1
            details.set(item.id, {
              id: item.id, orderNumber: current.orders.get(item.id), reference,
              reason: FAILURE_REASONS.get(item.reason ?? '') ?? 'The backend returned a failure without a diagnostic reason.',
              needsOrderIdForLogs: !reference,
            })
          } else {
            remaining.delete(item.id)
            if (item.status === 'skipped') {
              skipped += 1
              details.set(item.id, {
                id: item.id, orderNumber: current.orders.get(item.id),
                reason: `This order was no longer ${operation.state}.`,
              })
            } else {
              succeeded += 1
              if (permanentlyDeleting) purgeNotificationOrder(item.id)
            }
          }
          setProgress({ processed: succeeded + skipped + failed, total: requested.length, refreshing: false })
        })
        if (awaiting.size) break
        if (notStarted.length) {
          batchSize = Math.max(1, Math.floor(batchSize / 2))
          queue.unshift(...notStarted)
        }
      }
    } catch {
      // Keep unconfirmed and unsent orders selected if a request stops the batch.
    } finally {
      setProgress({ processed: succeeded + skipped + failed, total: requested.length, refreshing: true })
      for (const id of remaining) {
        if (!details.has(id)) {
          details.set(id, {
            id, orderNumber: current.orders.get(id),
            reason: 'The request stopped reporting results. Check the refreshed list before retrying.',
          })
        }
      }
      setIssues([...details.values()])
      const parts = [`${succeeded} ${operation.completed}.`]
      if (skipped) parts.push(`${skipped} skipped because they were no longer ${operation.state}.`)
      if (failed) parts.push(`${failed} failed and remain selected for retry.`)
      if (remaining.size > failed) parts.push(`${remaining.size - failed} unconfirmed or not processed. Check the refreshed list before retrying.`)
      setMessage(parts.join(' '))
      await Promise.allSettled([
        ...['orders', 'trash', 'dashboard'].map(key => queryClient.invalidateQueries({ queryKey: [key] })),
        ...(permanentlyDeleting ? ['notifications', 'notifications-activity', 'notifications-orders', 'notifications-order']
          .map(key => queryClient.invalidateQueries({ queryKey: [key] })) : []),
      ])
      updateCurrent(previous => remaining.size ? {
        ...previous,
        orders: new Map([...previous.orders].filter(([id]) => remaining.has(id))),
        review: null,
      } : null)
      submitting.current = false
      setPending(false)
      setProgress(null)
    }
  }

  return {
    selecting: current !== null,
    action: current?.action ?? null,
    pending,
    progress,
    message,
    issues,
    selectedCount,
    selectedOnPage,
    isSelected: (id: string) => current?.orders.has(id) ?? false,
    visibleCount: orders.length,
    review: current?.review ?? null,
    start: (action: BulkOrderAction) => {
      if (!enabled || submitting.current) return
      setMessage('')
      setIssues([])
      setSelection({ scope, action, orders: new Map(), review: null })
    },
    cancel: () => { if (!submitting.current) setSelection(null) },
    toggle,
    togglePage: () => {
      if (!current || submitting.current) return
      updateCurrent(previous => {
        const selected = new Map(previous.orders)
        const clearPage = orders.every(order => selected.has(order.id))
        for (const [id, orderNumber] of visibleOrders) {
          if (clearPage) selected.delete(id)
          else selected.set(id, orderNumber)
        }
        return { ...previous, orders: selected }
      })
    },
    reviewSelection: () => {
      if (selectedCount && !submitting.current) updateCurrent(previous => ({ ...previous, review: [...previous.orders.keys()] }))
    },
    closeReview: () => { if (!submitting.current) updateCurrent(previous => ({ ...previous, review: null })) },
    confirm,
  }
}
