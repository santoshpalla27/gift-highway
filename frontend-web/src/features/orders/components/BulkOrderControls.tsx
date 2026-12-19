import { useEffect, useId, useRef, type CSSProperties } from 'react'
import type { useBulkOrderAction } from '../hooks/useBulkOrderAction'

type BulkAction = ReturnType<typeof useBulkOrderAction>

const button: CSSProperties = {
  padding: '6px 10px', borderRadius: 8, fontSize: 13, fontWeight: 600,
  border: '1px solid #E4E6EF', background: '#FFFFFF', color: '#374151', whiteSpace: 'nowrap',
}
const danger: CSSProperties = { ...button, borderColor: '#FECACA', background: '#FEF2F2', color: '#B91C1C' }
const restore: CSSProperties = { ...button, borderColor: '#A7F3D0', background: '#ECFDF5', color: '#047857' }

const actionCopy = {
  archive: {
    verb: 'Move', suffix: ' to Trash?', action: 'Move to Trash', confirm: 'Move to Trash',
    description: 'The selected orders will disappear from active lists. An admin can restore them from Trash.',
  },
  restore: {
    verb: 'Restore', suffix: '?', action: 'Restore selected', confirm: 'Restore orders',
    description: 'The selected orders will return to active lists with their existing status and assignments.',
  },
  delete: {
    verb: 'Permanently delete', suffix: '?', action: 'Delete selected', confirm: 'Permanently delete',
    description: 'This permanently removes the selected orders and their attachments. This action cannot be undone.',
  },
}

export function BulkOrderControls({ bulk, fromTrash }: { bulk: BulkAction; fromTrash?: boolean }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const descriptionId = useId()
  const reviewCount = bulk.review?.length ?? 0
  const copy = actionCopy[bulk.action ?? (fromTrash ? 'delete' : 'archive')]
  const actionStyle = bulk.action === 'restore' ? restore : danger
  const references = [...new Set(bulk.issues.flatMap(issue => issue.reference ? [issue.reference] : []))]

  useEffect(() => {
    const element = dialog.current
    if (!element) return
    if (reviewCount && !element.open) element.showModal()
    if (!reviewCount && element.open) element.close()
  }, [reviewCount])

  return (
    <>
      {bulk.selecting ? (
        <div style={{ display: 'inline-flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
          <span aria-live="polite" style={{ fontSize: 13, color: '#475569' }}>
            {bulk.selectedCount} selected{bulk.selectedCount > bulk.selectedOnPage && ` · ${bulk.selectedOnPage} on this page`}
          </span>
          <button type="button" disabled={!bulk.selectedCount || bulk.pending} onClick={bulk.reviewSelection} style={actionStyle}>
            {copy.action}
          </button>
          <button type="button" disabled={bulk.pending} onClick={bulk.cancel} style={button}>Cancel</button>
        </div>
      ) : (
        <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
          {fromTrash && (
            <button type="button" aria-label="Restore multiple orders" disabled={!bulk.visibleCount || bulk.pending} onClick={() => bulk.start('restore')} style={restore}>
              Restore
            </button>
          )}
          <button type="button" disabled={!bulk.visibleCount || bulk.pending} onClick={() => bulk.start(fromTrash ? 'delete' : 'archive')} style={danger}>Delete</button>
        </div>
      )}
      {bulk.message && <span role="status" style={{ color: '#475569', fontSize: 13 }}>{bulk.message}</span>}
      {bulk.issues.length > 0 && (
        <details style={{ color: '#475569', fontSize: 13, maxWidth: '100%' }}>
          <summary style={{ cursor: 'pointer', color: '#4338CA', fontWeight: 600 }}>View details</summary>
          <div style={{ maxHeight: 180, overflowY: 'auto', marginTop: 6, padding: '8px 12px', background: '#FFFFFF', border: '1px solid #E4E6EF', borderRadius: 8 }}>
            <ul style={{ listStyle: 'none', margin: 0, padding: 0 }}>
              {bulk.issues.map(issue => (
                <li key={issue.id} style={{ marginBottom: 4, overflowWrap: 'anywhere' }}>
                  <strong>{issue.orderNumber === undefined ? issue.id : `Order #${issue.orderNumber}`}</strong>
                  {' — '}{issue.reason}
                  {issue.needsOrderIdForLogs && (
                    <div>Search backend logs for order ID <code>{issue.id}</code></div>
                  )}
                </li>
              ))}
            </ul>
            {references.map(reference => (
              <div key={reference} style={{ overflowWrap: 'anywhere' }}>Log reference <code>{reference}</code></div>
            ))}
          </div>
        </details>
      )}
      <style>{`.bulk-order-dialog::backdrop { background: rgba(15, 23, 42, 0.45); } .bulk-order-dialog button:disabled { opacity: 0.5; }`}</style>
      <dialog
        ref={dialog}
        className="bulk-order-dialog"
        aria-labelledby={titleId}
        aria-describedby={descriptionId}
        onCancel={event => { event.preventDefault(); bulk.closeReview() }}
        style={{ width: 'min(420px, calc(100% - 32px))', margin: 'auto', padding: 24, border: 'none', borderRadius: 16, color: '#111827', boxShadow: '0 20px 60px #0F172A33' }}
      >
        <h2 id={titleId} style={{ margin: 0, fontSize: 18 }}>
          {copy.verb} {reviewCount} {reviewCount === 1 ? 'order' : 'orders'}{copy.suffix}
        </h2>
        <p id={descriptionId} style={{ margin: '10px 0 20px', color: '#475569', fontSize: 14 }}>
          {copy.description}
        </p>
        {bulk.progress && (
          <div role="status" aria-live="polite" style={{ marginBottom: 18, color: '#475569', fontSize: 13 }}>
            <progress
              aria-label="Order progress"
              value={bulk.progress.processed}
              max={bulk.progress.total}
              style={{ display: 'block', width: '100%', height: 14, marginBottom: 6, accentColor: bulk.action === 'restore' ? '#047857' : '#4F46E5' }}
            />
            {bulk.progress.processed} of {bulk.progress.total} processed
            {bulk.progress.refreshing && ' · Refreshing lists…'}
          </div>
        )}
        <div style={{ display: 'flex', justifyContent: 'flex-end', flexWrap: 'wrap', gap: 8 }}>
          <button type="button" autoFocus disabled={bulk.pending} onClick={bulk.closeReview} style={button}>Cancel</button>
          <button type="button" disabled={!reviewCount || bulk.pending} onClick={bulk.confirm} style={actionStyle}>
            {bulk.pending ? 'Working…' : copy.confirm}
          </button>
        </div>
      </dialog>
    </>
  )
}

export function OrderSelectionCheckbox({ label, checked, mixed, disabled, onChange }: {
  label: string
  checked: boolean
  mixed?: boolean
  disabled?: boolean
  onChange: () => void
}) {
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (input.current) input.current.indeterminate = !!mixed
  }, [mixed])

  return (
    <input
      ref={input}
      type="checkbox"
      aria-label={label}
      title={label}
      checked={checked}
      disabled={disabled}
      onClick={event => event.stopPropagation()}
      onChange={onChange}
      style={{ width: 16, height: 16, accentColor: '#4F46E5', verticalAlign: 'middle' }}
    />
  )
}
