CREATE OR REPLACE VIEW eval_dash.judge_human_agreement AS
SELECT date_trunc('day', j.scored_at) AS ts, j.judge,
       (COUNT(*) FILTER (WHERE j.verdict = 'fail' AND h.verdict = 'fail'))::double precision
         / NULLIF(COUNT(*) FILTER (WHERE j.verdict = 'fail'), 0) AS fail_precision,
       (COUNT(*) FILTER (WHERE j.verdict = 'fail' AND h.verdict = 'fail'))::double precision
         / NULLIF(COUNT(*) FILTER (WHERE h.verdict = 'fail'), 0) AS fail_recall,
       COUNT(DISTINCT j.trace_id)::bigint AS n_traces
FROM eval_judge_scores j
JOIN eval_labels h ON h.trace_id = j.trace_id AND h.criterion = j.criterion
GROUP BY 1, j.judge;

DROP TABLE IF EXISTS eval_labeler_weights;
