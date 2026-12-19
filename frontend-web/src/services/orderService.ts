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

  bulkArchive: async (ids: string[]): Promise<OrderBatchResponse> => {
    const { data } = await apiClient.post<OrderBatchResponse>('/orders/bulk/archive', { ids })
    return data
  },

  restoreOrder: async (id: string): Promise<void> => {
    await apiClient.post(`/orders/${id}/restore`)
  },

  bulkRestore: async (ids: string[]): Promise<OrderBatchResponse> => {
    const { data } = await apiClient.post<OrderBatchResponse>('/orders/bulk/restore', { ids })
    return data
  },

  permanentDelete: async (id: string): Promise<void> => {
    await apiClient.delete(`/orders/${id}/permanent`)
  },

  bulkPermanentDelete: async (ids: string[]): Promise<OrderBatchResponse> => {
    const { data } = await apiClient.post<OrderBatchResponse>('/orders/bulk/permanent-delete', { ids })
    return data
  },

  listTrash: async (page = 1, limit = 50): Promise<{ orders: TrashOrder[]; total: number }> => {
    const res = await apiClient.get<{ orders: TrashOrder[]; total: number }>('/orders/trash', { params: { page, limit } })
    return { orders: res.data.orders ?? [], total: res.data.total ?? 0 }
  },
}
