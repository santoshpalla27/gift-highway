import { apiClient } from './apiClient'

export interface OrderBatchResult {
  id: string
  status: 'succeeded' | 'skipped' | 'failed'
  reason?: string
}

interface OrderBatchResponse {
  results: OrderBatchResult[]
  reference?: string
}

type ReportOrderResult = (result: OrderBatchResult, reference?: string) => void

async function runOrderBatch(action: string, ids: string[], report: ReportOrderResult): Promise<void> {
  const { data, headers } = await apiClient.post<OrderBatchResponse | ReadableStream<Uint8Array>>(
    `/orders/bulk/${action}`, { ids }, {
      adapter: 'fetch',
      responseType: 'stream',
      headers: { Accept: 'application/x-ndjson, application/json' },
    },
  )
  if ('results' in data) {
    data.results.forEach(result => report(result, data.reference))
    return
  }
  if (!String(headers['content-type']).includes('application/x-ndjson')) {
    const response: OrderBatchResponse = await new Response(data).json()
    response.results.forEach(result => report(result, response.reference))
    return
  }

  const reader = data.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  const readResult = (line: string) => {
    if (!line.trim()) return
    const entry: { result: OrderBatchResult; reference?: string } = JSON.parse(line)
    report(entry.result, entry.reference)
  }
  try {
    for (;;) {
      const { done, value } = await reader.read()
      buffer += decoder.decode(value, { stream: !done })
      const lines = buffer.split('\n')
      buffer = lines.pop() ?? ''
      lines.forEach(readResult)
      if (done) {
        readResult(buffer)
        break
      }
    }
  } finally {
    try {
      await reader.cancel()
    } catch {
      // The response may already have closed with an error.
    }
    reader.releaseLock()
  }
}

export interface Order {
  id: string
  order_number: number
  title: string
  order_description: string
  order_source: string
  description: string
  customer_name: string
  contact_number: string
  status: 'yet_to_start' | 'working' | 'waiting_for_client' | 'making' | 'done' | 'delivered'
  priority: 'low' | 'medium' | 'high' | 'urgent'
  assigned_to: string[]
  assigned_names: string[]
  created_by: string
  created_by_name: string
  due_date: string | null
  due_time: string | null
  order_value: number | null
  is_archived: boolean
  archived_at: string | null
  archived_by_name: string | null
  created_at: string
  updated_at: string
}

export interface TrashOrder {
  id: string
  order_number: number
  title: string
  order_description: string
  customer_name: string
  status: string
  archived_at: string | null
  archived_by_name: string | null
  completed_date: string | null
}

export interface ListOrdersParams {
  page?: number
  limit?: number
  search?: string
  status?: string
  priority?: string
  assigned_to?: string
  due_from?: string
  due_to?: string
  overdue?: string
  stale?: string
  sort_by?: string
  sort_dir?: string
  include_archived?: string
}

export interface UserOption {
  id: string
  name: string
}

export interface OrderEvent {
  id: string
  order_id: string
  type: string
  actor_id: string | null
  actor_name: string
  payload: Record<string, string>
  created_at: string
}

export const orderService = {
  listOrders: async (params: ListOrdersParams = {}): Promise<{ orders: Order[]; total: number }> => {
    const res = await apiClient.get<{ orders: Order[]; total: number }>('/orders', { params })
    return res.data
  },

  getOrder: async (id: string): Promise<Order> => {
    const res = await apiClient.get<{ order: Order }>(`/orders/${id}`)
    return res.data.order
  },

  createOrder: async (data: {
    order_description: string
    order_source?: string
    description: string
    customer_name: string
    contact_number?: string
    priority: string
    assigned_to?: string[]
    due_date?: string | null
    due_time?: string | null
    order_value?: number | null
  }): Promise<Order> => {
    const res = await apiClient.post<{ order: Order }>('/orders', data)
    return res.data.order
  },

  updateOrder: async (id: string, data: {
    order_description: string
    order_source?: string
    description: string
    customer_name: string
    contact_number?: string
    priority: string
    assigned_to?: string[]
    due_date?: string | null
    due_time?: string | null
    order_value?: number | null
  }): Promise<void> => {
    await apiClient.patch(`/orders/${id}`, data)
  },

  updateStatus: async (id: string, status: string): Promise<void> => {
    await apiClient.patch(`/orders/${id}/status`, { status })
  },

  listUsersForAssignment: async (): Promise<UserOption[]> => {
    const res = await apiClient.get<{ users: UserOption[] }>('/users')
    return res.data.users
  },

  listEvents: async (orderId: string, page = 1, limit = 30, sort: 'asc' | 'desc' = 'asc'): Promise<{ events: OrderEvent[]; total: number }> => {
    const res = await apiClient.get<{ events: OrderEvent[]; total: number }>(`/orders/${orderId}/events`, { params: { page, limit, sort } })
    return res.data
  },

  addComment: async (orderId: string, text: string): Promise<OrderEvent> => {
    const res = await apiClient.post<{ event: OrderEvent }>(`/orders/${orderId}/comments`, { text })
    return res.data.event
  },

  editComment: async (orderId: string, eventId: string, text: string): Promise<void> => {
    await apiClient.patch(`/orders/${orderId}/events/${eventId}`, { text })
  },

  deleteComment: async (orderId: string, eventId: string): Promise<void> => {
    await apiClient.delete(`/orders/${orderId}/events/${eventId}`)
  },

  archiveOrder: async (id: string): Promise<void> => {
    await apiClient.post(`/orders/${id}/archive`)
  },

  bulkArchive: (ids: string[], report: ReportOrderResult) => runOrderBatch('archive', ids, report),

  restoreOrder: async (id: string): Promise<void> => {
    await apiClient.post(`/orders/${id}/restore`)
  },

  bulkRestore: (ids: string[], report: ReportOrderResult) => runOrderBatch('restore', ids, report),

  permanentDelete: async (id: string): Promise<void> => {
    await apiClient.delete(`/orders/${id}/permanent`)
  },

  bulkPermanentDelete: (ids: string[], report: ReportOrderResult) => runOrderBatch('permanent-delete', ids, report),

  listTrash: async (page = 1, limit = 50): Promise<{ orders: TrashOrder[]; total: number }> => {
    const res = await apiClient.get<{ orders: TrashOrder[]; total: number }>('/orders/trash', { params: { page, limit } })
    return { orders: res.data.orders ?? [], total: res.data.total ?? 0 }
  },
}
