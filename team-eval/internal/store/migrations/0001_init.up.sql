CREATE TABLE eval_meta (
    key        VARCHAR(64) PRIMARY KEY,
    value      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_trace_snapshots (
    trace_id       TEXT PRIMARY KEY,
    request_id     TEXT NOT NULL DEFAULT '',
    user_hmac      TEXT NOT NULL DEFAULT '',
    tags           TEXT[] NOT NULL DEFAULT '{}',
    feature        TEXT NOT NULL DEFAULT '',
    arm            TEXT,
    guard_verdict  TEXT NOT NULL DEFAULT 'none',
    latency_ms     DOUBLE PRECISION,
    token_cost     DOUBLE PRECISION,
    question_hash  TEXT NOT NULL DEFAULT '',
    trace_ts       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    gold_verdict   TEXT,
    gold_criterion TEXT
);
CREATE UNIQUE INDEX eval_trace_snapshots_request_idx ON eval_trace_snapshots (request_id) WHERE request_id <> '';
CREATE INDEX eval_trace_snapshots_user_idx ON eval_trace_snapshots (user_hmac, question_hash, trace_ts);

CREATE TABLE eval_batches (
    batch_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    size         INT NOT NULL,
    criterion    TEXT NOT NULL,
    audience     TEXT NOT NULL,
    features     TEXT[] NOT NULL DEFAULT '{}',
    gold_ratio   DOUBLE PRECISION NOT NULL DEFAULT 0,
    repeat_ratio DOUBLE PRECISION NOT NULL DEFAULT 0,
    double_ratio DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_by   TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_items (
    item_id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id         UUID NOT NULL REFERENCES eval_batches (batch_id) ON DELETE CASCADE,
    trace_id         TEXT NOT NULL DEFAULT '',
    kind             TEXT NOT NULL DEFAULT 'ordinary',
    question         TEXT NOT NULL DEFAULT '',
    answer           TEXT NOT NULL DEFAULT '',
    cards            JSONB NOT NULL DEFAULT '[]',
    context          TEXT NOT NULL DEFAULT '',
    expected_verdict TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    synthetic        BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX eval_items_batch_idx ON eval_items (batch_id);
CREATE INDEX eval_items_batch_synthetic_idx ON eval_items (batch_id, synthetic);

CREATE TABLE eval_judge_scores (
    score_id   BIGSERIAL PRIMARY KEY,
    trace_id   TEXT NOT NULL,
    judge      TEXT NOT NULL,
    criterion  TEXT NOT NULL,
    verdict    TEXT NOT NULL,
    critique   TEXT NOT NULL DEFAULT '',
    scored_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_judge_scores_trace_idx ON eval_judge_scores (trace_id, criterion);
CREATE UNIQUE INDEX eval_judge_scores_trace_judge_idx ON eval_judge_scores (trace_id, judge);

CREATE TABLE eval_tasks (
    task_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id    UUID NOT NULL REFERENCES eval_batches (batch_id) ON DELETE CASCADE,
    item_id     UUID NOT NULL,
    labeler_id  TEXT NOT NULL,
    kind        TEXT NOT NULL DEFAULT 'ordinary',
    position    INT NOT NULL,
    answered_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_tasks_queue_idx ON eval_tasks (labeler_id, batch_id, position);

CREATE TABLE eval_labels (
    label_id      BIGSERIAL PRIMARY KEY,
    task_id       UUID UNIQUE REFERENCES eval_tasks (task_id) ON DELETE CASCADE,
    item_id       UUID REFERENCES eval_items (item_id) ON DELETE CASCADE,
    labeler_id    TEXT NOT NULL,
    trace_id      TEXT NOT NULL DEFAULT '',
    criterion     TEXT NOT NULL,
    verdict       TEXT NOT NULL,
    critique      TEXT NOT NULL DEFAULT '',
    edited_answer TEXT NOT NULL DEFAULT '',
    source        TEXT NOT NULL DEFAULT 'batch'
                  CONSTRAINT eval_labels_source_check
                  CHECK (source IN ('labeler', 'batch', 'moderator_review', 'buyer_thumb', 'behaviour')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    mode          TEXT NOT NULL DEFAULT 'blind'
                  CONSTRAINT eval_labels_mode_check CHECK (mode IN ('blind', 'assisted', 'covert'))
);
CREATE INDEX eval_labels_trace_idx ON eval_labels (trace_id, criterion);
CREATE UNIQUE INDEX eval_labels_buyer_thumb_uidx ON eval_labels (trace_id, labeler_id) WHERE source = 'buyer_thumb';
CREATE UNIQUE INDEX eval_labels_behaviour_uidx ON eval_labels (trace_id) WHERE source = 'behaviour';

CREATE TABLE eval_writebacks (
    writeback_id BIGSERIAL PRIMARY KEY,
    label_id     BIGINT NOT NULL REFERENCES eval_labels (label_id) ON DELETE CASCADE,
    trace_id     TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'pending',
    attempts     INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_review_items (
    item_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trace_id    TEXT NOT NULL,
    question    TEXT NOT NULL DEFAULT '',
    answer      TEXT NOT NULL DEFAULT '',
    cards       JSONB NOT NULL DEFAULT '[]',
    status      TEXT NOT NULL DEFAULT 'open',
    verdict     TEXT,
    reason      TEXT NOT NULL DEFAULT '',
    resolved_by TEXT,
    resolved_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    user_hmac   TEXT NOT NULL DEFAULT '',
    trace_ts    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX eval_review_items_trace_uidx ON eval_review_items (trace_id);
CREATE INDEX eval_review_items_open_idx ON eval_review_items (created_at, item_id) WHERE status = 'open';
CREATE INDEX eval_review_items_user_idx ON eval_review_items (user_hmac) WHERE user_hmac <> '';
CREATE INDEX eval_review_items_trace_ts_idx ON eval_review_items (trace_ts);

CREATE TABLE eval_buyer_feedback (
    feedback_id BIGSERIAL PRIMARY KEY,
    request_id  TEXT NOT NULL,
    user_hmac   TEXT NOT NULL,
    helpful     BOOLEAN NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_buyer_feedback_user_idx ON eval_buyer_feedback (user_hmac);

CREATE TABLE eval_pending_feedback (
    request_id     TEXT NOT NULL,
    principal_id   TEXT NOT NULL,
    principal_hmac TEXT NOT NULL,
    verdict        TEXT NOT NULL CHECK (verdict IN ('pass', 'fail')),
    expires_at     TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (request_id, principal_id)
);
CREATE INDEX eval_pending_feedback_expires_idx ON eval_pending_feedback (expires_at);
CREATE INDEX eval_pending_feedback_principal_idx ON eval_pending_feedback (principal_id);

CREATE TABLE eval_behaviour (
    behaviour_id BIGSERIAL PRIMARY KEY,
    request_id   TEXT NOT NULL,
    user_hmac    TEXT NOT NULL DEFAULT '',
    label        TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_behaviour_user_idx ON eval_behaviour (user_hmac);

CREATE TABLE eval_ab_daily (
    arm                   TEXT NOT NULL,
    day                   DATE NOT NULL,
    replies               BIGINT NOT NULL DEFAULT 0,
    card_clicks           BIGINT NOT NULL DEFAULT 0,
    add_to_carts          BIGINT NOT NULL DEFAULT 0,
    errors                BIGINT NOT NULL DEFAULT 0,
    p95_latency_ms        DOUBLE PRECISION NOT NULL DEFAULT 0,
    token_cost            DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    consented_impressions BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (arm, day)
);

CREATE TABLE eval_l1_runs (
    run_row_id             BIGSERIAL PRIMARY KEY,
    run_id                 TEXT NOT NULL,
    commit_sha             TEXT NOT NULL DEFAULT '',
    suite                  TEXT NOT NULL DEFAULT '',
    feature                TEXT NOT NULL,
    scenario               TEXT NOT NULL DEFAULT '',
    passed                 INT NOT NULL,
    total                  INT NOT NULL,
    tolerated_failure_rate DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (run_id, feature, scenario)
);

CREATE TABLE eval_labeler_stats (
    stat_id           BIGSERIAL PRIMARY KEY,
    labeler_pseudonym TEXT NOT NULL,
    gold_accuracy     DOUBLE PRECISION,
    self_consistency  DOUBLE PRECISION,
    kappa             DOUBLE PRECISION,
    n_labels          INT NOT NULL DEFAULT 0,
    weight            DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_labeler_weights (
    labeler_id TEXT PRIMARY KEY,
    weight     DOUBLE PRECISION NOT NULL
);

CREATE TABLE eval_score_purge_queue (
    trace_id   TEXT PRIMARY KEY,
    attempts   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_erasure_events (
    event_id   TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_erased_users (
    user_hmac  TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE SCHEMA eval_dash;

CREATE VIEW eval_dash.l1_pass_rate AS
SELECT date_trunc('hour', created_at) AS ts, feature, scenario,
       SUM(passed)::bigint AS passed, SUM(total)::bigint AS total
FROM eval_l1_runs
GROUP BY 1, feature, scenario;

CREATE VIEW eval_dash.judge_pass_rate AS
SELECT date_trunc('day', scored_at) AS ts, judge, criterion,
       COUNT(*) FILTER (WHERE verdict = 'pass')::bigint AS passed,
       COUNT(*)::bigint AS total
FROM eval_judge_scores
GROUP BY 1, judge, criterion;

CREATE VIEW eval_dash.judge_human_agreement AS
WITH weighted AS (
    SELECT l.trace_id, l.criterion, l.verdict, COALESCE(w.weight, 1) AS weight
    FROM eval_labels l
    LEFT JOIN eval_labeler_weights w ON w.labeler_id = l.labeler_id
    WHERE l.source IN ('batch', 'moderator_review')
),
consensus AS (
    SELECT trace_id, criterion,
           CASE WHEN COALESCE(SUM(weight) FILTER (WHERE verdict = 'fail'), 0) / SUM(weight) > 0.5
                THEN 'fail' ELSE 'pass' END AS verdict
    FROM weighted
    WHERE weight > 0
    GROUP BY trace_id, criterion
),
compared AS (
    SELECT date_trunc('day', t.trace_ts AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS ts,
           j.judge, j.verdict AS judge_verdict, c.verdict AS human_verdict
    FROM eval_judge_scores j
    JOIN eval_trace_snapshots t ON t.trace_id = j.trace_id
    JOIN consensus c ON c.trace_id = j.trace_id AND c.criterion = j.criterion
)
SELECT ts, judge,
       (COUNT(*) FILTER (WHERE judge_verdict = 'fail' AND human_verdict = 'fail'))::double precision
         / NULLIF(COUNT(*) FILTER (WHERE judge_verdict = 'fail'), 0) AS fail_precision,
       (COUNT(*) FILTER (WHERE judge_verdict = 'fail' AND human_verdict = 'fail'))::double precision
         / NULLIF(COUNT(*) FILTER (WHERE human_verdict = 'fail'), 0) AS fail_recall,
       COUNT(*)::bigint AS n_traces
FROM compared
GROUP BY ts, judge;

CREATE VIEW eval_dash.labeler_reliability AS
SELECT date_trunc('day', created_at) AS ts,
       labeler_pseudonym,
       gold_accuracy, self_consistency, kappa, n_labels, weight
FROM eval_labeler_stats;

CREATE VIEW eval_dash.ab_arm_metrics AS
SELECT arm, day, replies,
       card_clicks::double precision / NULLIF(consented_impressions, 0) AS card_click_rate,
       add_to_carts::double precision / NULLIF(consented_impressions, 0) AS add_to_cart_rate,
       errors::double precision / NULLIF(replies, 0) AS error_rate,
       p95_latency_ms, token_cost
FROM eval_ab_daily;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eval_svc') THEN
        CREATE ROLE eval_svc NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eval_ro') THEN
        CREATE ROLE eval_ro LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

ALTER ROLE eval_ro PASSWORD '__EVAL_RO_PASSWORD__';

REVOKE ALL ON SCHEMA public FROM eval_ro;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO eval_svc;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO eval_svc;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO eval_svc;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO eval_svc;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO eval_svc;
GRANT USAGE ON SCHEMA eval_dash TO eval_ro;
GRANT SELECT ON ALL TABLES IN SCHEMA eval_dash TO eval_ro;
