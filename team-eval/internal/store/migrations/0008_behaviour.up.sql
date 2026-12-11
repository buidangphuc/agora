ALTER TABLE eval_labels DROP CONSTRAINT eval_labels_source_check;
ALTER TABLE eval_labels ADD CONSTRAINT eval_labels_source_check CHECK (source IN ('labeler', 'batch', 'moderator_review', 'buyer_thumb', 'behaviour'));
CREATE UNIQUE INDEX eval_labels_behaviour_uidx ON eval_labels (trace_id) WHERE source = 'behaviour';
ALTER TABLE eval_ab_daily ADD COLUMN consented_impressions BIGINT NOT NULL DEFAULT 0;
CREATE OR REPLACE VIEW eval_dash.ab_arm_metrics AS
SELECT arm, day, replies,
       card_clicks::double precision / NULLIF(consented_impressions, 0) AS card_click_rate,
       add_to_carts::double precision / NULLIF(consented_impressions, 0) AS add_to_cart_rate,
       errors::double precision / NULLIF(replies, 0) AS error_rate,
       p95_latency_ms, token_cost
FROM eval_ab_daily;
