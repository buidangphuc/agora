CREATE TABLE eval_trace_snapshots (
    trace_id       TEXT PRIMARY KEY,
    request_id     TEXT NOT NULL DEFAULT '',
    user_hmac      TEXT NOT NULL DEFAULT '',
    tags           TEXT[] NOT NULL DEFAULT '{}',
    feature        TEXT NOT NULL DEFAULT '',
    arm            TEXT NOT NULL DEFAULT '',
    guard_verdict  TEXT NOT NULL DEFAULT 'none',
    latency_ms     DOUBLE PRECISION NOT NULL DEFAULT 0,
    token_cost     DOUBLE PRECISION NOT NULL DEFAULT 0,
    question_hash  TEXT NOT NULL DEFAULT '',
    question       TEXT,
    answer         TEXT,
    cards          JSONB,
    context        TEXT,
    trace_ts       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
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
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_items_batch_idx ON eval_items (batch_id);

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

CREATE TABLE eval_tasks (
    task_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id    UUID NOT NULL REFERENCES eval_batches (batch_id) ON DELETE CASCADE,
    item_id     UUID NOT NULL REFERENCES eval_items (item_id) ON DELETE CASCADE,
    labeler_id  TEXT NOT NULL,
    kind        TEXT NOT NULL DEFAULT 'ordinary',
    position    INT NOT NULL,
    answered_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_tasks_queue_idx ON eval_tasks (labeler_id, batch_id, position);

CREATE TABLE eval_labels (
    label_id      BIGSERIAL PRIMARY KEY,
    task_id       UUID NOT NULL UNIQUE REFERENCES eval_tasks (task_id) ON DELETE CASCADE,
    item_id       UUID NOT NULL REFERENCES eval_items (item_id) ON DELETE CASCADE,
    labeler_id    TEXT NOT NULL,
    trace_id      TEXT NOT NULL DEFAULT '',
    criterion     TEXT NOT NULL,
    verdict       TEXT NOT NULL,
    critique      TEXT NOT NULL DEFAULT '',
    edited_answer TEXT NOT NULL DEFAULT '',
    source        TEXT NOT NULL DEFAULT 'labeler',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_labels_trace_idx ON eval_labels (trace_id, criterion);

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
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE eval_buyer_feedback (
    feedback_id BIGSERIAL PRIMARY KEY,
    request_id  TEXT NOT NULL,
    user_hmac   TEXT NOT NULL,
    helpful     BOOLEAN NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_buyer_feedback_user_idx ON eval_buyer_feedback (user_hmac);

CREATE TABLE eval_behaviour (
    behaviour_id BIGSERIAL PRIMARY KEY,
    request_id   TEXT NOT NULL,
    user_hmac    TEXT NOT NULL DEFAULT '',
    label        TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX eval_behaviour_user_idx ON eval_behaviour (user_hmac);

CREATE TABLE eval_ab_daily (
    arm           TEXT NOT NULL,
    day           DATE NOT NULL,
    replies       BIGINT NOT NULL DEFAULT 0,
    card_clicks   BIGINT NOT NULL DEFAULT 0,
    add_to_carts  BIGINT NOT NULL DEFAULT 0,
    errors        BIGINT NOT NULL DEFAULT 0,
    p95_latency_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
    token_cost    DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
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
    stat_id          BIGSERIAL PRIMARY KEY,
    labeler_pseudonym TEXT NOT NULL,
    gold_accuracy    DOUBLE PRECISION,
    self_consistency DOUBLE PRECISION,
    kappa            DOUBLE PRECISION,
    n_labels         INT NOT NULL DEFAULT 0,
    weight           DOUBLE PRECISION NOT NULL DEFAULT 0,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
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
SELECT date_trunc('day', j.scored_at) AS ts, j.judge,
       (COUNT(*) FILTER (WHERE j.verdict = 'fail' AND h.verdict = 'fail'))::double precision
         / NULLIF(COUNT(*) FILTER (WHERE j.verdict = 'fail'), 0) AS fail_precision,
       (COUNT(*) FILTER (WHERE j.verdict = 'fail' AND h.verdict = 'fail'))::double precision
         / NULLIF(COUNT(*) FILTER (WHERE h.verdict = 'fail'), 0) AS fail_recall,
       COUNT(DISTINCT j.trace_id)::bigint AS n_traces
FROM eval_judge_scores j
JOIN eval_labels h ON h.trace_id = j.trace_id AND h.criterion = j.criterion
GROUP BY 1, j.judge;

CREATE VIEW eval_dash.labeler_reliability AS
SELECT date_trunc('day', created_at) AS ts,
       labeler_pseudonym,
       gold_accuracy, self_consistency, kappa, n_labels, weight
FROM eval_labeler_stats;

CREATE VIEW eval_dash.ab_arm_metrics AS
SELECT arm, day, replies,
       card_clicks::double precision / NULLIF(replies, 0) AS card_click_rate,
       add_to_carts::double precision / NULLIF(replies, 0) AS add_to_cart_rate,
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
