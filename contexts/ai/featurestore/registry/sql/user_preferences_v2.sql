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
w AS (
  SELECT * FROM (VALUES ('view', 1.0), ('click', 2.0), ('add_to_cart', 5.0)) AS t(event_type, weight)
),
scored AS (
  SELECT e.user_key, l.category_id, sum(w.weight) AS score
  FROM cons e
  JOIN w ON w.event_type = e.event_type
  JOIN listings l ON l.listing_id = e.listing_id
  WHERE l.category_id IS NOT NULL AND l.category_id <> '' AND strpos(l.category_id, ',') = 0
    AND e.occurred_at > $as_of - INTERVAL 30 DAY
  GROUP BY e.user_key, l.category_id
),
ranked AS (
  SELECT user_key, category_id,
    row_number() OVER (PARTITION BY user_key ORDER BY score DESC, category_id) AS rn
  FROM scored
)
SELECT user_key AS entity_id,
  string_agg(category_id, ',' ORDER BY rn) AS preferred_categories
FROM ranked
WHERE rn <= 3
GROUP BY user_key
