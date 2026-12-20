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
    progress: 'Moving orders to Trash',
  },
  restore: {
    verb: 'Restore', suffix: '?', action: 'Restore selected', confirm: 'Restore orders',
    description: 'The selected orders will return to active lists with their existing status and assignments.',
    progress: 'Restoring orders',
  },
  delete: {
    verb: 'Permanently delete', suffix: '?', action: 'Delete selected', confirm: 'Permanently delete',
    description: 'This permanently removes the selected orders and their attachments. This action cannot be undone.',
    progress: 'Permanently deleting orders',
  },
}

export function BulkOrderControls({ bulk, fromTrash }: { bulk: BulkAction; fromTrash?: boolean }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const descriptionId = useId()
  const reviewCount = bulk.review?.length ?? 0
  const percent = bulk.progress ? Math.floor(bulk.progress.processed * 100 / bulk.progress.total) : 0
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
      <style>{`
        .bulk-order-dialog::backdrop { background: rgba(15, 23, 42, 0.45); }
        .bulk-order-dialog button:disabled { opacity: 0.5; }
        .bulk-order-progress {
          --progress-start: #4338CA;
          --progress-end: #6366F1;
          --progress-track: #E0E7FF;
          --progress-text: #3730A3;
          --progress-surface: #F5F5FF;
          margin-bottom: 18px;
          padding: 12px 14px;
          border: 1px solid var(--progress-track);
          border-radius: 12px;
          background: var(--progress-surface);
          font-size: 13px;
        }
        .bulk-order-progress[data-action="restore"] {
          --progress-start: #047857;
          --progress-end: #059669;
          --progress-track: #D1FAE5;
          --progress-text: #065F46;
          --progress-surface: #F0FDF7;
        }
        .bulk-order-progress[data-action="delete"] {
          --progress-start: #B91C1C;
          --progress-end: #EF4444;
          --progress-track: #FEE2E2;
          --progress-text: #991B1B;
          --progress-surface: #FFF5F5;
        }
        .bulk-order-progress-heading, .bulk-order-progress-meta {
          display: flex;
          justify-content: space-between;
          align-items: center;
          flex-wrap: wrap;
          gap: 4px 12px;
          font-variant-numeric: tabular-nums;
        }
        .bulk-order-progress-heading { font-weight: 600; color: #0F172A; }
        .bulk-order-progress-meta { color: #475569; font-size: 12px; }
        .bulk-order-progress-percent {
          border-radius: 6px;
          padding: 2px 7px;
          background: var(--progress-track);
          color: var(--progress-text);
          font-weight: 700;
        }
        .bulk-order-progress-bar {
          appearance: none;
          display: block;
          width: 100%;
          height: 9px;
          margin: 9px 0 8px;
          overflow: hidden;
          border: 0;
          border-radius: 999px;
          background: var(--progress-track);
        }
        .bulk-order-progress-bar::-webkit-progress-bar { background: var(--progress-track); border-radius: 999px; }
        .bulk-order-progress-bar::-webkit-progress-value {
          border-radius: 999px;
          background: linear-gradient(90deg, var(--progress-start), var(--progress-end));
        }
        .bulk-order-progress-bar::-moz-progress-bar {
          border-radius: 999px;
          background: linear-gradient(90deg, var(--progress-start), var(--progress-end));
        }
      `}</style>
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
          <div className="bulk-order-progress" data-action={bulk.action}>
            <div className="bulk-order-progress-heading">
              <span>{copy.progress}</span>
              <span className="bulk-order-progress-percent" aria-hidden="true">{percent}%</span>
            </div>
            <progress
              className="bulk-order-progress-bar"
              aria-label="Order progress"
              aria-valuetext={`${bulk.progress.processed} of ${bulk.progress.total} processed`}
              value={bulk.progress.processed}
              max={bulk.progress.total}
            />
            <div className="bulk-order-progress-meta" role="status">
              <span>{bulk.progress.processed} of {bulk.progress.total} processed</span>
              {bulk.progress.refreshing && <span>Refreshing lists…</span>}
            </div>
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
