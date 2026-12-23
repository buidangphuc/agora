DROP SCHEMA IF EXISTS eval_dash CASCADE;
DROP TABLE IF EXISTS eval_erased_users, eval_erasure_events, eval_score_purge_queue, eval_labeler_weights,
    eval_labeler_stats, eval_l1_runs, eval_ab_daily, eval_behaviour, eval_pending_feedback, eval_buyer_feedback,
    eval_review_items, eval_writebacks, eval_labels, eval_tasks, eval_judge_scores, eval_items, eval_batches,
    eval_trace_snapshots, eval_meta;
