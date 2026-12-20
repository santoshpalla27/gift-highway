CREATE TABLE order_audit_events (
    id BIGSERIAL PRIMARY KEY,
    order_id UUID NOT NULL,
    order_number INTEGER NOT NULL,
    actor_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('created', 'updated', 'status_changed', 'archived', 'restored', 'deleted')),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    snapshot JSONB NOT NULL,
    exported_at TIMESTAMPTZ
);

CREATE INDEX order_audit_events_pending ON order_audit_events (id) WHERE exported_at IS NULL;
CREATE INDEX order_audit_events_period ON order_audit_events (occurred_at, id);

CREATE TABLE audit_report_schedule (
    kind TEXT PRIMARY KEY CHECK (kind IN ('daily', 'monthly')),
    next_period DATE NOT NULL,
    tracking_started_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE audit_report_deliveries (
    kind TEXT NOT NULL REFERENCES audit_report_schedule (kind),
    period_start DATE NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (kind, period_start)
);

-- Include the migration period and identify any partial coverage in its report.
INSERT INTO audit_report_schedule (kind, next_period)
VALUES
    ('daily', (now() AT TIME ZONE 'Asia/Kolkata')::date),
    ('monthly', date_trunc('month', now() AT TIME ZONE 'Asia/Kolkata')::date);
