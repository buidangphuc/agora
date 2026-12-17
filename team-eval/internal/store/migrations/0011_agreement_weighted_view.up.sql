CREATE TABLE eval_labeler_weights (
    labeler_id TEXT PRIMARY KEY,
    weight     DOUBLE PRECISION NOT NULL
);

CREATE OR REPLACE VIEW eval_dash.judge_human_agreement AS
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

REVOKE ALL ON eval_labeler_weights FROM eval_ro;
GRANT SELECT, INSERT, UPDATE, DELETE ON eval_labeler_weights TO eval_svc;
GRANT SELECT ON eval_dash.judge_human_agreement TO eval_ro;
