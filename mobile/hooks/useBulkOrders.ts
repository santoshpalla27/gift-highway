import { useEffect, useRef, useState } from 'react'
import { AppState } from 'react-native'
import { runOrderBatch } from '../services/orderBatch'
import type { MobileBulkOrderAction } from '../services/orderService'

interface BulkOrderOptions {
  action: MobileBulkOrderAction
  enabled: boolean
  scope: string
  online: boolean
  orders: readonly { id: string; order_number: number }[]
  refresh: () => Promise<boolean>
}

interface BulkResult {
  scope: string
  message: string
  needsRefresh: boolean
  issues: { orderNumber: number; reason: string; reference?: string }[]
}

const FAILURE_REASONS: ReadonlyMap<string, string> = new Map([
  ['batch_timeout', 'The batch timed out before this order started.'],
  ['order_timeout', 'The request timed out while processing this order.'],
  ['request_interrupted', 'The request was interrupted.'],
  ['database_busy', 'Another database operation prevented the change.'],
  ['query_canceled', 'The database canceled this change.'],
])

function appIsActive() {
  return AppState.currentState == null || AppState.currentState === 'active'
}

export function useBulkOrders(options: BulkOrderOptions) {
  const { action, enabled, scope, online, orders } = options
  const [selection, setSelection] = useState<{ scope: string; orders: Map<string, number> } | null>(null)
  const [reviewing, setReviewing] = useState(false)
  const [progress, setProgress] = useState<{ processed: number; total: number; refreshing?: boolean } | null>(null)
  const [result, setResult] = useState<BulkResult | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const mounted = useRef(true)
  const latest = useRef(options)
  const running = useRef<{ stopped: boolean } | null>(null)
  const refreshLock = useRef(false)
  latest.current = options

  const current = enabled && selection?.scope === scope ? selection : null
  const recentResult = enabled && result?.scope === scope ? result : null
  const loadedOrders = new Map(orders.map(order => [order.id, order.order_number]))
  const allLoadedSelected = loadedOrders.size > 0 && [...loadedOrders.keys()].every(id => current?.orders.has(id))

  useEffect(() => {
    mounted.current = true
    const subscription = AppState.addEventListener('change', state => {
      if (state !== 'active' && running.current) running.current.stopped = true
    })
    return () => {
      mounted.current = false
      if (running.current) running.current.stopped = true
      subscription.remove()
    }
  }, [])

  useEffect(() => {
    setSelection(previous => previous && enabled && previous.scope === scope ? previous : null)
    setReviewing(false)
  }, [enabled, scope])

  function updateSelection(update: (selected: Map<string, number>) => void) {
    if (!current || running.current) return
    setSelection(previous => {
      if (previous?.scope !== scope) return previous
      const next = new Map(previous.orders)
      update(next)
      return { ...previous, orders: next }
    })
  }

  async function refreshList() {
    if (!online || running.current || refreshLock.current || !recentResult?.needsRefresh) return
    refreshLock.current = true
    setRefreshing(true)
    try {
      if (await latest.current.refresh() && mounted.current) {
        setResult(previous => previous?.scope === scope ? { ...previous, needsRefresh: false } : previous)
      }
    } finally {
      refreshLock.current = false
      if (mounted.current) setRefreshing(false)
    }
  }

  async function confirm() {
    if (!current?.orders.size || !reviewing || !online || !appIsActive() || running.current || recentResult?.needsRefresh) return
    const selected = current.orders
    const job = { stopped: false }
    const canUseList = () => mounted.current && latest.current.enabled && latest.current.scope === scope
    running.current = job
    setResult(null)
    setProgress({ processed: 0, total: selected.size })
    try {
      const { outcomes, unconfirmed, notSent } = await runOrderBatch(
        action, [...selected.keys()],
        () => canUseList() && !job.stopped && latest.current.online && appIsActive(),
        processed => { if (mounted.current) setProgress({ processed, total: selected.size }) },
      )
      if (!canUseList()) return

      const failed = outcomes.filter(item => item.status === 'failed')
      const skipped = outcomes.filter(item => item.status === 'skipped')
      const succeeded = outcomes.length - failed.length - skipped.length
      const issues: BulkResult['issues'] = [
        ...failed.map(item => ({
          orderNumber: selected.get(item.id)!,
          reason: FAILURE_REASONS.get(item.reason ?? '') ?? 'The server could not complete the change.',
          reference: item.reference,
        })),
        ...skipped.map(item => ({
          orderNumber: selected.get(item.id)!,
          reason: action === 'restore' ? 'This order was no longer in Trash.' : 'This order was no longer active.',
        })),
        ...unconfirmed.map(id => ({ orderNumber: selected.get(id)!, reason: 'The server result could not be confirmed. Check the refreshed list before selecting this order again.' })),
        ...notSent.map(id => ({ orderNumber: selected.get(id)!, reason: 'This order was not sent.' })),
      ]
      const message = [`${succeeded} ${action === 'restore' ? 'restored' : 'moved to Trash'}.`]
      if (skipped.length) message.push(`${skipped.length} skipped.`)
      if (failed.length) message.push(`${failed.length} failed and remain selected.`)
      if (unconfirmed.length) message.push(`${unconfirmed.length} unconfirmed.`)
      if (notSent.length) message.push(`${notSent.length} not sent.`)
      setProgress({ processed: outcomes.length, total: selected.size, refreshing: true })
      const refreshed = appIsActive() && latest.current.online ? await latest.current.refresh() : false
      if (!canUseList()) return

      const retryable = new Set([...failed.map(item => item.id), ...notSent])
      const retry = new Map([...selected].filter(([id]) => retryable.has(id)))
      setSelection(retry.size ? { scope, orders: retry } : null)
      setResult({ scope, message: message.join(' '), issues, needsRefresh: !refreshed })
    } finally {
      running.current = null
      if (mounted.current) {
        setReviewing(false)
        setProgress(null)
      }
    }
  }

  return {
    action, online, progress, refreshing,
    selecting: current !== null,
    count: current?.orders.size ?? 0,
    loadedCount: loadedOrders.size,
    allLoadedSelected,
    result: recentResult,
    reviewOpen: (reviewing && current !== null) || progress !== null,
    checked: (id: string) => current?.orders.has(id) ?? false,
    start: () => {
      if (!enabled || running.current || recentResult?.needsRefresh || !loadedOrders.size) return
      setResult(null)
      setSelection({ scope, orders: new Map() })
    },
    cancel: () => {
      if (!running.current) setSelection(null)
    },
    dismissResult: () => {
      if (!recentResult?.needsRefresh) setResult(null)
    },
    toggle: (id: string) => updateSelection(selected => {
      const orderNumber = loadedOrders.get(id)
      if (orderNumber === undefined) return
      if (selected.has(id)) selected.delete(id)
      else selected.set(id, orderNumber)
    }),
    toggleLoaded: () => updateSelection(selected => {
      for (const [id, orderNumber] of loadedOrders) {
        if (allLoadedSelected) selected.delete(id)
        else selected.set(id, orderNumber)
      }
    }),
    review: () => {
      if (current?.orders.size && online && !recentResult?.needsRefresh && !running.current) setReviewing(true)
    },
    closeReview: () => { if (!running.current) setReviewing(false) },
    confirm, refreshList,
  }
}
