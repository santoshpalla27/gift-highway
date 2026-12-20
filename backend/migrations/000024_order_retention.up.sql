CREATE TABLE order_file_cleanup (
    order_id UUID PRIMARY KEY,
    sweep_after TIMESTAMPTZ NOT NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX order_file_cleanup_due ON order_file_cleanup (next_attempt_at, order_id);

-- Previously deleted orders may still have files left by the old cleanup path.
INSERT INTO order_file_cleanup (order_id, sweep_after)
SELECT order_id, occurred_at + interval '20 minutes'
FROM order_audit_events
WHERE action = 'deleted'
ON CONFLICT (order_id) DO NOTHING;

CREATE TABLE audit_storage_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    snapshot_exported BOOLEAN NOT NULL,
    activity_archived BOOLEAN NOT NULL DEFAULT FALSE
);

INSERT INTO audit_storage_state (id, snapshot_exported)
SELECT 1, EXISTS (SELECT 1 FROM order_audit_events WHERE exported_at IS NOT NULL);

CREATE INDEX order_audit_events_order ON order_audit_events (order_id, id);
CREATE INDEX order_audit_events_deleted ON order_audit_events (id) WHERE action = 'deleted' AND exported_at IS NOT NULL;
