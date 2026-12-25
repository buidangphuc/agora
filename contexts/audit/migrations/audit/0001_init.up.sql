CREATE TABLE audit_events (
    id          VARCHAR(64)  PRIMARY KEY,
    actor_id    VARCHAR(64)  NOT NULL DEFAULT '',
    action      VARCHAR(128) NOT NULL,
    target_type VARCHAR(64)  NOT NULL DEFAULT '',
    target_id   VARCHAR(64)  NOT NULL DEFAULT '',
    metadata    JSONB        NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_events_action_created ON audit_events (action, created_at DESC);
CREATE INDEX idx_audit_events_actor_created ON audit_events (actor_id, created_at DESC);
CREATE INDEX idx_audit_events_target_created ON audit_events (target_type, target_id, created_at DESC);
