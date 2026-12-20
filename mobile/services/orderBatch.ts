import { orderService, type MobileBulkOrderAction, type OrderBatchResponse } from './orderService'

type OrderOutcome = OrderBatchResponse['results'][number] & { reference?: string }

export async function runOrderBatch(
  action: MobileBulkOrderAction,
  selectedIds: string[],
  canContinue: () => boolean,
  onProgress: (processed: number) => void,
) {
  const queue = [...selectedIds]
  const outcomes: OrderOutcome[] = []
  const unconfirmed: string[] = []
  let batchSize = 20

  while (queue.length && canContinue()) {
    const batch = queue.splice(0, batchSize)
    let response: OrderBatchResponse
    try {
      response = await orderService.bulkChangeOrders(action, batch)
      if (!Array.isArray(response?.results)) throw new Error('Missing order batch results')
    } catch {
      unconfirmed.push(...batch)
      break
    }
    const byId = new Map(response.results.map(result => [result.id, result]))
    const notStarted: string[] = []
    for (const id of batch) {
      const result = byId.get(id)
      if (!result || !['succeeded', 'skipped', 'failed'].includes(result.status)) {
        unconfirmed.push(id)
      } else if (result.status === 'failed' && result.reason === 'batch_timeout' && batchSize > 1) {
        // The backend confirms these orders were never attempted.
        notStarted.push(id)
      } else {
        outcomes.push({ ...result, reference: response.reference })
      }
    }
    if (notStarted.length) {
      batchSize = Math.max(1, Math.floor(batchSize / 2))
      queue.unshift(...notStarted)
    }
    onProgress(outcomes.length)
    if (unconfirmed.length) break
  }
  return { outcomes, unconfirmed, notSent: queue }
}
