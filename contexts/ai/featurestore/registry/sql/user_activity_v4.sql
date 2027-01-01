WITH denied AS (
  SELECT user_key, max(occurred_at) AS denied_at FROM events
  WHERE consent_personalization = false GROUP BY user_key
),
cons AS (
  SELECT e.*
  FROM events e
  LEFT JOIN denied n ON n.user_key = e.user_key
  WHERE e.user_key IS NOT NULL AND e.user_key <> '' AND e.occurred_at <= $as_of
    AND e.consent_personalization IS TRUE AND coalesce(e.consent_version, 0) > 0
    AND (n.denied_at IS NULL OR e.occurred_at > n.denied_at)
),
ev AS (
  SELECT user_key,
    count(*) FILTER (WHERE event_type = 'view') AS views_7d,
    count(*) FILTER (WHERE event_type = 'click') AS clicks_7d,
    count(*) FILTER (WHERE event_type = 'add_to_cart') AS add_to_cart_7d
  FROM cons
  WHERE occurred_at > $as_of - INTERVAL 7 DAY
  GROUP BY user_key
),
keys AS (
  SELECT DISTINCT c.user_key, n.denied_at
  FROM cons c LEFT JOIN denied n ON n.user_key = c.user_key
),
latest AS (
  SELECT f.user_id, f.fact,
    row_number() OVER (
      PARTITION BY f.user_id, CASE WHEN f.fact IN ('favorite_added', 'favorite_removed') THEN 'f:' || f.listing_id
                                   ELSE 's:' || f.seller_id END
      ORDER BY f.occurred_at DESC, f.event_id DESC) AS rn
  FROM facts f JOIN keys k ON k.user_key = f.user_id
  WHERE f.fact IN ('favorite_added', 'favorite_removed', 'seller_followed', 'seller_unfollowed')
    AND f.occurred_at > $as_of - INTERVAL 13 MONTH AND f.occurred_at <= $as_of
    AND (k.denied_at IS NULL OR f.occurred_at > k.denied_at)
),
cur AS (
  SELECT user_id,
    count(*) FILTER (WHERE fact = 'favorite_added') AS favorites_current,
    count(*) FILTER (WHERE fact = 'seller_followed') AS follows_current
  FROM latest WHERE rn = 1
  GROUP BY user_id
),
ord AS (
  SELECT o.buyer_id AS user_id, count(DISTINCT o.order_id) AS paid_orders_30d
  FROM orders o JOIN keys k ON k.user_key = o.buyer_id
  WHERE o.status = 'PAID'
    AND o.occurred_at > $as_of - INTERVAL 30 DAY AND o.occurred_at <= $as_of
    AND (k.denied_at IS NULL OR COALESCE(o.ordered_at, o.occurred_at) > k.denied_at)
  GROUP BY o.buyer_id
)
SELECT k.user_key AS entity_id,
  coalesce(ev.views_7d, 0)::BIGINT AS views_7d,
  coalesce(ev.clicks_7d, 0)::BIGINT AS clicks_7d,
  coalesce(ev.add_to_cart_7d, 0)::BIGINT AS add_to_cart_7d,
  coalesce(cur.favorites_current, 0)::BIGINT AS favorites_current,
  coalesce(cur.follows_current, 0)::BIGINT AS follows_current,
  coalesce(ord.paid_orders_30d, 0)::BIGINT AS paid_orders_30d
FROM keys k
LEFT JOIN ev ON ev.user_key = k.user_key
LEFT JOIN cur ON cur.user_id = k.user_key
LEFT JOIN ord ON ord.user_id = k.user_key
