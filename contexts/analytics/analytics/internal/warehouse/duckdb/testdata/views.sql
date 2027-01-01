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
  CAST(sum(line_amount) AS BIGINT)  AS line_amount,
  COALESCE(min(ordered_at), min(occurred_at)) AS ordered_at
FROM order_facts
GROUP BY order_id, listing_id, variant_id
HAVING sum(quantity) > 0 OR sum(line_amount) > 0;
CREATE OR REPLACE VIEW stock_current AS
WITH fact AS (
  SELECT *, left(event_id, length(event_id) - length(variant_id) - 1) AS envelope_id
  FROM stock_facts
), latest_full AS (
  SELECT listing_id, envelope_id
  FROM fact
  WHERE full_listing
  QUALIFY row_number() OVER (PARTITION BY listing_id ORDER BY occurred_at DESC, envelope_id DESC) = 1
), newest AS (
  SELECT listing_id, variant_id, stock, occurred_at
  FROM fact
  QUALIFY row_number() OVER (PARTITION BY listing_id, variant_id ORDER BY occurred_at DESC, event_id DESC) = 1
)
SELECT n.listing_id, n.variant_id, n.stock, n.occurred_at
FROM newest n
WHERE NOT EXISTS (SELECT 1 FROM latest_full l WHERE l.listing_id = n.listing_id)
  OR EXISTS (
    SELECT 1 FROM latest_full l JOIN fact f ON f.listing_id = l.listing_id AND f.envelope_id = l.envelope_id
    WHERE f.listing_id = n.listing_id AND f.variant_id = n.variant_id
  );
CREATE OR REPLACE VIEW stock_spells AS
WITH fact AS (
  SELECT *, left(event_id, length(event_id) - length(variant_id) - 1) AS envelope_id
  FROM stock_facts
), full_event AS (
  SELECT DISTINCT listing_id, occurred_at, envelope_id
  FROM fact
  WHERE full_listing
), unit AS (
  SELECT DISTINCT listing_id, variant_id
  FROM fact
), absence AS (
  SELECT u.listing_id, u.variant_id, e.occurred_at, e.envelope_id
  FROM full_event e
  JOIN unit u ON u.listing_id = e.listing_id
  WHERE NOT EXISTS (
    SELECT 1 FROM fact f
    WHERE f.listing_id = u.listing_id AND f.variant_id = u.variant_id AND f.envelope_id = e.envelope_id
  )
), timeline AS (
  SELECT listing_id, variant_id, stock, occurred_at, envelope_id FROM fact
  UNION ALL
  SELECT listing_id, variant_id, NULL, occurred_at, envelope_id FROM absence
), ended AS (
  SELECT *, lead(occurred_at) OVER (PARTITION BY listing_id, variant_id ORDER BY occurred_at, envelope_id) AS ended_at
  FROM timeline
)
SELECT listing_id, variant_id, stock, occurred_at AS started_at, ended_at
FROM ended
WHERE stock IS NOT NULL;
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
