import { apiClient } from './apiClient'

export type MobileBulkOrderAction = 'archive' | 'restore' | 'permanent-delete'

export interface OrderBatchResponse {
  reference?: string
  results: { id: string; status: 'succeeded' | 'skipped' | 'failed'; reason?: string }[]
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
  created_at: string
  updated_at: string
  is_archived: boolean
  archived_by_name: string | null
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

export interface UserOption {
  id: string
  name: string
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
}

export interface ListOrdersParams {
  search?: string
  status?: string
  priority?: string
  assigned_to?: string
  due_from?: string
  due_to?: string
  overdue?: string
  stale?: string
  page?: number
  limit?: number
}

export const orderService = {
  listOrders: async (params: ListOrdersParams = {}): Promise<{ orders: Order[]; total: number }> => {
    const res = await apiClient.get<{ orders: Order[]; total: number }>('/orders', { params })
    return res.data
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

  getOrder: async (id: string): Promise<Order> => {
    const res = await apiClient.get<{ order: Order }>(`/orders/${id}`)
    return res.data.order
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

  deleteComment: async (orderId: string, eventId: string): Promise<void> => {
    await apiClient.delete(`/orders/${orderId}/events/${eventId}`)
  },

  editComment: async (orderId: string, eventId: string, text: string): Promise<void> => {
    await apiClient.patch(`/orders/${orderId}/events/${eventId}`, { text })
  },

  archiveOrder: async (id: string): Promise<void> => {
    await apiClient.post(`/orders/${id}/archive`)
  },

  restoreOrder: async (id: string): Promise<void> => {
    await apiClient.post(`/orders/${id}/restore`)
  },

  bulkChangeOrders: async (action: MobileBulkOrderAction, ids: string[]): Promise<OrderBatchResponse> => {
    const { data } = await apiClient.post<OrderBatchResponse>(`/orders/bulk/${action}`, { ids }, { timeout: 15_000 })
    return data
  },

  permanentDelete: async (id: string): Promise<void> => {
    await apiClient.delete(`/orders/${id}/permanent`)
  },

  listTrash: async (page = 1, limit = 30): Promise<{ orders: TrashOrder[]; total: number }> => {
    const res = await apiClient.get<{ orders: TrashOrder[]; total: number }>('/orders/trash', { params: { page, limit } })
    return { orders: res.data.orders ?? [], total: res.data.total ?? 0 }
  },
}
