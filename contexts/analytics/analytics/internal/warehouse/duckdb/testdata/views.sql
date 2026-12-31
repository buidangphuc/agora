CREATE OR REPLACE VIEW favorites_current AS
SELECT user_id, listing_id, occurred_at
FROM (
  SELECT user_id, listing_id, fact, occurred_at,
    row_number() OVER (PARTITION BY user_id, listing_id ORDER BY occurred_at DESC, event_id DESC) AS rn
  FROM engagement_facts
  WHERE fact IN ('favorite_added', 'favorite_removed')
) WHERE rn = 1 AND fact = 'favorite_added';
CREATE OR REPLACE VIEW follows_current AS
SELECT user_id, seller_id, occurred_at
FROM (
  SELECT user_id, seller_id, fact, occurred_at,
    row_number() OVER (PARTITION BY user_id, seller_id ORDER BY occurred_at DESC, event_id DESC) AS rn
  FROM engagement_facts
  WHERE fact IN ('seller_followed', 'seller_unfollowed')
) WHERE rn = 1 AND fact = 'seller_followed';
CREATE OR REPLACE VIEW order_facts_net AS
SELECT
  order_id,
  listing_id,
  variant_id,
  max(seller_id)                    AS seller_id,
  max(buyer_id)                     AS buyer_id,
  min(occurred_at)                  AS occurred_at,
  CAST(sum(quantity) AS BIGINT)     AS quantity,
  CAST(sum(line_amount) AS BIGINT)  AS line_amount
FROM order_facts
GROUP BY order_id, listing_id, variant_id
HAVING sum(quantity) > 0 OR sum(line_amount) > 0;
CREATE OR REPLACE VIEW ga4_events AS
SELECT
  event_id,
  CASE event_type WHEN 'click' THEN 'select_item' WHEN 'favorite' THEN 'add_to_wishlist' WHEN 'impression' THEN 'view_item_list' WHEN 'view' THEN 'view_item' ELSE event_type END AS event_name,
  listing_id AS item_id,
  session_id,
  anonymous_id,
  page_path,
  referrer AS page_referrer,
  position AS index,
  search_query AS search_term,
  occurred_at,
  principal_id,
  principal_type,
  properties,
  placement_id,
  impression_id,
  model_version,
  currency,
  value,
  price,
  quantity,
  transaction_id,
  coupon,
  item_category,
  item_list_id,
  item_list_name,
  event_group_id,
  shipping_tier,
  payment_type
FROM tracking_events;
CREATE OR REPLACE VIEW tracking_identity AS
SELECT anonymous_id, any_value(principal_id) AS principal_id
FROM tracking_events
WHERE principal_type = 'user' AND anonymous_id <> ''
GROUP BY anonymous_id
HAVING count(DISTINCT principal_id) = 1;
CREATE OR REPLACE VIEW tracking_events_resolved AS
SELECT t.*, CASE
  WHEN t.principal_type = 'user' THEN t.principal_id
  WHEN i.principal_id IS NOT NULL THEN i.principal_id
  ELSE 'anon:' || t.anonymous_id END AS user_key
FROM tracking_events t LEFT JOIN tracking_identity i USING (anonymous_id);
CREATE OR REPLACE VIEW tracking_events_attributed AS
WITH win AS (
  SELECT user_pseudo_id, source, medium, campaign, landing_page, ts,
    LEAST(COALESCE(LEAD(ts) OVER (PARTITION BY user_pseudo_id ORDER BY ts), ended_at + INTERVAL 30 MINUTE),
          ended_at + INTERVAL 30 MINUTE) AS win_end
  FROM ga4_sessions WHERE user_pseudo_id IS NOT NULL AND user_pseudo_id <> ''
)
SELECT r.*,
  COALESCE(w.source, '(none)') AS source,
  COALESCE(w.medium, '(none)') AS medium,
  COALESCE(w.campaign, '(none)') AS campaign,
  COALESCE(w.landing_page, '(none)') AS landing_page
FROM tracking_events_resolved r LEFT JOIN win w
  ON r.ga_client_id = w.user_pseudo_id AND r.occurred_at >= w.ts AND r.occurred_at < w.win_end;
