import { useState, useEffect, useId, useRef } from 'react'
import { useCreateOrder, useUpdateOrder, useUsersForAssignment } from '../hooks/useOrders'
import type { Order } from '../../../services/orderService'
import { staffPortalApi } from '../../../services/portalService'
import { DateInput } from '../../../components/system/DateInput'

interface Props {
  order?: Order | null
  onClose: () => void
  onSuccess?: (message: string) => void
  canReassign?: boolean
}

const PRIORITIES = ['low', 'medium', 'high', 'urgent'] as const

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === 'object') {
    const e = err as { response?: { data?: { error?: string } }; message?: string }
    if (e.response?.data?.error) return e.response.data.error
    if (e.message) return e.message
  }
  return fallback
}

export function OrderModal({ order, onClose, onSuccess, canReassign = true }: Props) {
  const isEdit = !!order
  const { mutate: createOrder, isPending: creating } = useCreateOrder()
  const { mutate: updateOrder, isPending: updating } = useUpdateOrder()
  const { data: users = [] } = useUsersForAssignment()

  const [orderDescription, setOrderDescription] = useState('')
  const [orderSource, setOrderSource] = useState('')
  const [customerName, setCustomerName] = useState('')
  const [contactNumber, setContactNumber] = useState('')
  const [description, setDescription] = useState('')
  const [priority, setPriority] = useState<string>('medium')
  const [assignedTo, setAssignedTo] = useState<string[]>([])
  const [dueDate, setDueDate] = useState('')
  const [dueTime, setDueTime] = useState('')
  const [orderValue, setOrderValue] = useState('')
  const [assignOpen, setAssignOpen] = useState(false)
  const contactNumberId = useId()
  const orderValueId = useId()
  const assignId = useId()
  const formBody = useRef<HTMLDivElement>(null)
  const assignTrigger = useRef<HTMLButtonElement>(null)
  const [error, setError] = useState('')
  const [createPortal, _setCreatePortal] = useState(false)

  useEffect(() => {
    if (order) {
      setOrderDescription(order.order_description ?? '')
      setOrderSource(order.order_source ?? '')
      setCustomerName(order.customer_name)
      setContactNumber(order.contact_number ?? '')
      setDescription(order.description)
      setPriority(order.priority)
      setAssignedTo(order.assigned_to ?? [])
      setDueDate(order.due_date ?? '')
      setDueTime(order.due_time ?? '')
      setOrderValue(order.order_value != null ? String(order.order_value) : '')
    }
  }, [order])

  useEffect(() => {
    if (assignOpen && formBody.current) {
      formBody.current.scrollTop = formBody.current.scrollHeight
    }
  }, [assignOpen, users.length])

  const isPending = creating || updating

  const toggleUser = (id: string) => {
    setAssignedTo(prev =>
      prev.includes(id) ? prev.filter(x => x !== id) : [...prev, id]
    )
  }

  const handleSubmit = () => {
    if (!orderDescription.trim() || !customerName.trim()) {
      setError('Order Description and Customer Name are required.')
      return
    }
    if (isPending) return
    const parsedOrderValue = canReassign && orderValue !== '' ? Number(orderValue) : null
    if (parsedOrderValue !== null && !Number.isFinite(parsedOrderValue)) {
      setError('Enter a valid order value.')
      return
    }
    setError('')
    const payload = {
      order_description: orderDescription.trim(),
      order_source: orderSource || undefined,
      customer_name: customerName.trim(),
      contact_number: contactNumber.trim(),
      description: description.trim(),
      priority,
      assigned_to: assignedTo,
      due_date: dueDate || null,
      due_time: dueTime || null,
      order_value: canReassign ? parsedOrderValue : undefined,
    }
    if (isEdit) {
      updateOrder({ id: order!.id, data: payload }, {
        onSuccess: () => { onClose(); onSuccess?.('Order updated successfully') },
        onError: (err) => setError(extractErrorMessage(err, 'Failed to update order. Please try again.')),
      })
    } else {
      createOrder(payload, {
        onSuccess: async (created) => {
          if (createPortal) {
            try { await staffPortalApi.createPortal(created.id, customerName.trim()) } catch (_) {}
          }
          onClose()
          onSuccess?.('Order created successfully')
        },
        onError: (err) => setError(extractErrorMessage(err, 'Failed to create order. Please try again.')),
      })
    }
  }

  return (
    <div 
      onMouseDown={e => { if (e.target === e.currentTarget) (window as any)._modalClickDown = true }}
      onMouseUp={e => { if (e.target === e.currentTarget && (window as any)._modalClickDown) onClose(); (window as any)._modalClickDown = false }}
      style={{
        position: 'fixed', inset: 0, zIndex: 500,
        display: 'flex', alignItems: 'center', justifyContent: 'center',
        background: 'rgba(15, 23, 42, 0.4)', backdropFilter: 'blur(4px)',
        animation: 'fadeIn 0.2s ease',
      }}>
      <style>{`
        @keyframes fadeIn { from { opacity: 0 } to { opacity: 1 } }
        @keyframes slideUp { from { opacity: 0; transform: translateY(10px) } to { opacity: 1; transform: translateY(0) } }
        .modal-input {
          width: 100%; padding: 10px 14px; border-radius: 8px; border: 1px solid #E2E8F0;
          font-size: 14px; color: #0F172A; background: #FFFFFF; box-sizing: border-box;
          outline: none; transition: border-color 0.15s ease, box-shadow 0.15s ease;
        }
        .modal-input:focus { border-color: #94A3B8; box-shadow: 0 0 0 2px rgba(226,232,240,0.5); }
        .modal-label { display: block; font-size: 13px; font-weight: 600; color: #475569; margin-bottom: 6px; }
        .assign-list {
          margin-top: 6px; max-height: min(220px, 30vh); overflow-y: auto;
          background: #FFFFFF; border: 1px solid #E2E8F0; border-radius: 8px;
        }
        .assign-row {
          display: flex; align-items: center; justify-content: space-between;
          width: 100%; padding: 10px 14px; cursor: pointer; text-align: left;
          background: #FFFFFF; border: 0; border-bottom: 1px solid #F1F5F9;
          transition: background 0.1s ease;
        }
        .assign-row:last-child { border-bottom: none; }
        .assign-row:hover, .assign-row[aria-pressed="true"] { background: #F8FAFC; }
        .assign-row:focus-visible { outline: 2px solid #6366F1; outline-offset: -2px; }
      `}</style>

      <div style={{
        background: '#FFFFFF', borderRadius: '16px', width: '100%', maxWidth: '560px',
        maxHeight: '90vh', overflow: 'hidden', boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)',
        margin: '16px', animation: 'slideUp 0.3s cubic-bezier(0.16, 1, 0.3, 1)',
        display: 'flex', flexDirection: 'column'
      }} onClick={e => e.stopPropagation()}>

        {/* Header */}
        <div style={{ padding: '24px 32px 20px', borderBottom: '1px solid #F1F5F9', display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', flexShrink: 0 }}>
          <div>
            <div style={{ fontSize: '20px', fontWeight: 700, color: '#0F172A', letterSpacing: '-0.01em' }}>
              {isEdit ? 'Edit Order' : 'Create Order'}
            </div>
            <div style={{ fontSize: '14px', color: '#64748B', marginTop: '4px' }}>
              {isEdit ? `Updating Order #${order!.order_number}` : 'Fill in the operational details'}
            </div>
          </div>
          <button
            onClick={onClose}
            style={{
              background: '#F8FAFC', padding: '6px', border: '1px solid #E2E8F0', borderRadius: '8px',
              cursor: 'pointer', color: '#64748B', display: 'flex', alignItems: 'center', transition: 'all 0.15s ease'
            }}
            onMouseOver={e => { e.currentTarget.style.background = '#F1F5F9'; e.currentTarget.style.color = '#0F172A' }}
            onMouseOut={e => { e.currentTarget.style.background = '#F8FAFC'; e.currentTarget.style.color = '#64748B' }}
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
          </button>
        </div>

        {/* Body */}
        <div ref={formBody} style={{ padding: '24px 32px', display: 'flex', flexDirection: 'column', gap: '20px', minHeight: 0, overflowY: 'auto' }}>
          {error && (
            <div style={{ background: '#FEF2F2', border: '1px solid #FCA5A5', borderRadius: '8px', padding: '12px 16px', fontSize: '13px', color: '#B91C1C', display: 'flex', alignItems: 'center', gap: '8px' }}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>
              {error}
            </div>
          )}

          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '20px' }}>
            <div style={{ gridColumn: '1 / -1' }}>
              <label className="modal-label">Order ID</label>
              <div className="modal-input" style={{ background: '#F8FAFC', color: '#64748B', display: 'flex', alignItems: 'center', gap: '8px', cursor: 'default' }}>
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="#9CA3AF" strokeWidth="2"><rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
                <span>{isEdit ? `Order #${order!.order_number} (auto-generated)` : 'Auto-assigned on creation'}</span>
              </div>
            </div>
            <div style={{ gridColumn: '1 / -1' }}>
              <label className="modal-label">Order Description *</label>
              <input className="modal-input" value={orderDescription} onChange={e => setOrderDescription(e.target.value)} placeholder="e.g. Wedding Cake - John" />
            </div>
            <div>
              <label className="modal-label">Order Source</label>
              <select className="modal-input" value={orderSource} onChange={e => setOrderSource(e.target.value)}>
                <option value="">— None —</option>
                <option value="amazon">Amazon</option>
                <option value="b2b">B2B</option>
                <option value="store">Store</option>
                <option value="whatsapp">WhatsApp</option>
                <option value="online">Online</option>
                <option value="google_ads">Google Ads</option>
                <option value="insta_ads">Insta Ads</option>
                <option value="meta">Meta</option>
              </select>
            </div>
            <div>
              <label className="modal-label">Customer Name *</label>
              <input className="modal-input" value={customerName} onChange={e => setCustomerName(e.target.value)} />
            </div>
            <div>
              <label className="modal-label" htmlFor={contactNumberId}>Contact Number</label>
              <input
                id={contactNumberId}
                className="modal-input"
                value={contactNumber}
                onChange={e => setContactNumber(e.target.value.replace(/[^0-9]/g, ''))}
                type="tel"
                inputMode="numeric"
              />
            </div>
            <div style={{ gridColumn: '1 / -1' }}>
              <label className="modal-label">Description</label>
              <textarea
                className="modal-input"
                style={{ minHeight: '80px', resize: 'vertical' }}
                value={description}
                onChange={e => setDescription(e.target.value)}
              />
            </div>
            <div style={!canReassign ? { gridColumn: '1 / -1' } : {}}>
              <label className="modal-label">Priority</label>
              <select className="modal-input" value={priority} onChange={e => setPriority(e.target.value)}>
                {PRIORITIES.map(p => (
                  <option key={p} value={p}>{p.charAt(0).toUpperCase() + p.slice(1)}</option>
                ))}
              </select>
            </div>
            {canReassign && (
              <div>
                <label className="modal-label" htmlFor={orderValueId}>
                  Order Value
                  <span style={{ marginLeft: 6, fontSize: 11, fontWeight: 500, color: '#8B5CF6', background: '#EDE9FE', padding: '1px 7px', borderRadius: 999 }}>Admin only</span>
                </label>
                <div style={{ position: 'relative' }}>
                  <span style={{
                    position: 'absolute', left: 13, top: '50%', transform: 'translateY(-50%)',
                    fontSize: 14, fontWeight: 600, color: '#475569', pointerEvents: 'none', userSelect: 'none'
                  }}>₹</span>
                  <input
                    id={orderValueId}
                    className="modal-input"
                    style={{ paddingLeft: 28 }}
                    type="text"
                    inputMode="decimal"
                    placeholder="e.g. 5000"
                    value={orderValue}
                    onChange={e => {
                      const amount = e.target.value.replace(',', '.')
                      if (/^[0-9]*(\.[0-9]{0,2})?$/.test(amount)) setOrderValue(amount)
                    }}
                  />
                </div>
              </div>
            )}
            <div style={{ gridColumn: '1 / -1' }}>
              <label className="modal-label">Due Date</label>
              <div style={{ display: 'flex', gap: '8px' }}>
                <DateInput value={dueDate} onChange={setDueDate} className="modal-input" style={{ flex: 1 }} />
                <input className="modal-input" type="time" value={dueTime} onChange={e => setDueTime(e.target.value)} onClick={e => (e.currentTarget as any).showPicker?.() } style={{ width: '140px', flexShrink: 0, cursor: 'pointer' }} />
              </div>
            </div>
            {canReassign && <div
              style={{ gridColumn: '1 / -1', minWidth: 0 }}
              onKeyDown={e => {
                if (e.key === 'Escape' && assignOpen) {
                  e.stopPropagation()
                  setAssignOpen(false)
                  assignTrigger.current?.focus()
                }
              }}
            >
              <label className="modal-label" id={`${assignId}-label`} htmlFor={`${assignId}-trigger`}>Assign To</label>
              <button
                ref={assignTrigger}
                id={`${assignId}-trigger`}
                type="button"
                aria-expanded={assignOpen}
                aria-controls={assignOpen ? `${assignId}-list` : undefined}
                aria-labelledby={`${assignId}-label ${assignId}-selection`}
                className="modal-input"
                style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '8px', cursor: 'pointer', userSelect: 'none' }}
                onClick={() => setAssignOpen(o => !o)}
              >
                <span id={`${assignId}-selection`} style={{ color: assignedTo.length > 0 ? '#0F172A' : '#94A3B8', fontSize: '14px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {assignedTo.length === 0
                    ? '— Unassigned —'
                    : users.filter(u => assignedTo.includes(u.id)).map(u => u.name.split(' ')[0]).join(', ')}
                </span>
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#94A3B8" strokeWidth="2" style={{ transform: assignOpen ? 'rotate(180deg)' : 'none', transition: 'transform 0.15s ease', flexShrink: 0 }}>
                  <polyline points="6 9 12 15 18 9"/>
                </svg>
              </button>
              {assignOpen && (
                <div id={`${assignId}-list`} className="assign-list" role="group" aria-labelledby={`${assignId}-label`}>
                  <button
                    type="button"
                    className="assign-row"
                    aria-pressed={assignedTo.length === 0}
                    onClick={() => setAssignedTo([])}
                  >
                    <span style={{ fontSize: '14px', color: assignedTo.length === 0 ? '#0F172A' : '#64748B', fontWeight: assignedTo.length === 0 ? 600 : 400 }}>
                      — Unassigned —
                    </span>
                    {assignedTo.length === 0 && (
                      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#0F172A" strokeWidth="2.5"><polyline points="20 6 9 17 4 12"/></svg>
                    )}
                  </button>
                  {users.map(u => {
                    const selected = assignedTo.includes(u.id)
                    return (
                      <button
                        key={u.id}
                        type="button"
                        className="assign-row"
                        aria-pressed={selected}
                        onClick={() => toggleUser(u.id)}
                      >
                        <span style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                          <span aria-hidden="true" style={{
                            width: '28px', height: '28px', borderRadius: '50%',
                            background: selected ? '#EEF2FF' : '#F1F5F9',
                            color: selected ? '#6366F1' : '#64748B',
                            display: 'flex', alignItems: 'center', justifyContent: 'center',
                            fontSize: '11px', fontWeight: 700, flexShrink: 0
                          }}>
                            {u.name.split(' ').map((n: string) => n[0]).join('').substring(0, 2).toUpperCase()}
                          </span>
                          <span style={{ fontSize: '14px', color: selected ? '#0F172A' : '#475569', fontWeight: selected ? 600 : 400 }}>
                            {u.name}
                          </span>
                        </span>
                        <span aria-hidden="true" style={{
                          width: '18px', height: '18px', borderRadius: '4px',
                          border: selected ? 'none' : '1.5px solid #CBD5E1',
                          background: selected ? '#6366F1' : 'transparent',
                          display: 'flex', alignItems: 'center', justifyContent: 'center',
                          flexShrink: 0
                        }}>
                          {selected && (
                            <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="#FFFFFF" strokeWidth="3"><polyline points="20 6 9 17 4 12"/></svg>
                          )}
                        </span>
                      </button>
                    )
                  })}
                </div>
              )}
            </div>}
          </div>
        </div>

        {/* PORTAL HIDDEN: "Generate customer portal link" checkbox removed — see docs/portal-hidden.md to restore */}

        {/* Footer */}
        <div style={{ padding: '20px 32px', borderTop: '1px solid #F1F5F9', background: '#FAFAFA', display: 'flex', gap: '12px', justifyContent: 'flex-end', flexShrink: 0 }}>
          <button
            onClick={onClose}
            disabled={isPending}
            style={{
              padding: '10px 20px', borderRadius: '8px', border: '1px solid #E2E8F0',
              background: '#FFFFFF', color: '#475569', fontSize: '14px', fontWeight: 600, cursor: 'pointer',
              transition: 'background 0.15s ease'
            }}
            onMouseOver={e => e.currentTarget.style.background = '#F8FAFC'}
            onMouseOut={e => e.currentTarget.style.background = '#FFFFFF'}
          >
            Cancel
          </button>
          <button
            onClick={handleSubmit}
            disabled={isPending}
            style={{
              padding: '10px 24px', borderRadius: '8px', border: 'none',
              background: isPending ? '#64748B' : '#0F172A', color: '#FFFFFF',
              fontSize: '14px', fontWeight: 600, cursor: isPending ? 'not-allowed' : 'pointer',
              transition: 'background 0.15s ease', boxShadow: '0 2px 4px rgba(0,0,0,0.1)',
              display: 'flex', alignItems: 'center', gap: '8px', minWidth: '120px', justifyContent: 'center'
            }}
            onMouseOver={e => { if (!isPending) e.currentTarget.style.background = '#1E293B' }}
            onMouseOut={e => { if (!isPending) e.currentTarget.style.background = '#0F172A' }}
          >
            {isPending && (
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" style={{ animation: 'spin 0.8s linear infinite' }}>
                <path d="M21 12a9 9 0 1 1-6.219-8.56"/>
                <style>{`@keyframes spin { to { transform: rotate(360deg) } }`}</style>
              </svg>
            )}
            {isPending ? 'Saving…' : isEdit ? 'Save Changes' : 'Create Order'}
          </button>
        </div>
      </div>
    </div>
  )
}
