package query

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

const (
	retentionRepeatDays = 30
	maxWeeklyBuckets    = 64
	unassignedVariant   = "unassigned"
)

func (r *DuckDBRepository) RetentionCohorts(ctx context.Context, from time.Time, weeks int, now time.Time) ([]RetentionCohortRow, error) {
	start := vntime.Monday(from)
	end := start.AddDate(0, 0, weeks*7)
	now = now.UTC()
	vietnamNow := now.Add(vntime.Offset)
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
WITH su AS (
  SELECT user_key, min(occurred_at) AS first_at
  FROM %[1]s
  WHERE event_type = '%[6]s' AND user_key NOT LIKE '%[7]s%%'
  GROUP BY user_key
),
co AS (
  SELECT user_key, CAST(%[4]s AS DATE) AS sday, CAST(date_trunc('week', %[4]s) AS DATE) AS cw
  FROM su
),
co_in AS (
  SELECT * FROM co WHERE cw >= CAST(? AS DATE) AND cw < CAST(? AS DATE)
),
act AS (
  SELECT DISTINCT e.user_key, CAST(%[5]s AS DATE) AS d
  FROM %[1]s e JOIN co_in c ON e.user_key = c.user_key
),
dn AS (
  SELECT c.cw,
    count(*) FILTER (WHERE CAST(c.sday + 2 AS TIMESTAMP) <= CAST(? AS TIMESTAMP)) AS d1e,
    count(*) FILTER (WHERE CAST(c.sday + 2 AS TIMESTAMP) <= CAST(? AS TIMESTAMP)
      AND EXISTS (SELECT 1 FROM act a WHERE a.user_key = c.user_key AND a.d = c.sday + 1)) AS d1a,
    count(*) FILTER (WHERE CAST(c.sday + 8 AS TIMESTAMP) <= CAST(? AS TIMESTAMP)) AS d7e,
    count(*) FILTER (WHERE CAST(c.sday + 8 AS TIMESTAMP) <= CAST(? AS TIMESTAMP)
      AND EXISTS (SELECT 1 FROM act a WHERE a.user_key = c.user_key AND a.d = c.sday + 7)) AS d7a,
    count(*) FILTER (WHERE CAST(c.sday + 31 AS TIMESTAMP) <= CAST(? AS TIMESTAMP)) AS d30e,
    count(*) FILTER (WHERE CAST(c.sday + 31 AS TIMESTAMP) <= CAST(? AS TIMESTAMP)
      AND EXISTS (SELECT 1 FROM act a WHERE a.user_key = c.user_key AND a.d = c.sday + 30)) AS d30a,
    count(*) AS size
  FROM co_in c GROUP BY c.cw
),
ord AS (
  SELECT o.buyer_id AS user_key, o.order_id, min(o.occurred_at) AS t
  FROM %[2]s o JOIN co_in c ON o.buyer_id = c.user_key
  GROUP BY o.buyer_id, o.order_id
),
fst AS (
  SELECT user_key, min(t) AS ft FROM ord GROUP BY user_key
),
rep AS (
  SELECT c.cw,
    count(*) FILTER (WHERE f.ft + INTERVAL %[3]d DAY <= CAST(? AS TIMESTAMP)) AS re,
    count(*) FILTER (WHERE f.ft + INTERVAL %[3]d DAY <= CAST(? AS TIMESTAMP)
      AND EXISTS (SELECT 1 FROM ord x WHERE x.user_key = f.user_key AND x.t > f.ft
                  AND x.t <= f.ft + INTERVAL %[3]d DAY)) AS rb
  FROM fst f JOIN co_in c ON c.user_key = f.user_key GROUP BY c.cw
)
SELECT CAST(dn.cw AS VARCHAR), dn.size, dn.d1a, dn.d1e, dn.d7a, dn.d7e, dn.d30a, dn.d30e,
       COALESCE(rep.rb, 0), COALESCE(rep.re, 0)
FROM dn LEFT JOIN rep USING (cw)
ORDER BY dn.cw`, warehouse.ResolvedViewName, warehouse.OrderFactsNetViewName, retentionRepeatDays,
		vietnamTime("first_at"), vietnamTime("e.occurred_at"), warehouse.EventSignUp, warehouse.AnonUserKeyPrefix)
	rows, err := r.db.QueryContext(ctx, q, start, end,
		vietnamNow, vietnamNow, vietnamNow, vietnamNow, vietnamNow, vietnamNow, now, now)
	if err != nil {
		return nil, fmt.Errorf("retention cohorts query: %w", err)
	}
	var out []RetentionCohortRow
	for rows.Next() {
		var c RetentionCohortRow
		if err := rows.Scan(&c.CohortWeek, &c.CohortSize, &c.D1Active, &c.D1Eligible, &c.D7Active, &c.D7Eligible,
			&c.D30Active, &c.D30Eligible, &c.RepeatBuyers, &c.RepeatEligible); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan retention cohort: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("iterate retention cohorts: %w", err)
	}
	_ = rows.Close()
	if len(out) == 0 {
		return out, nil
	}

	//nolint:gosec // only fixed identifiers are interpolated
	wq := fmt.Sprintf(`
WITH co AS (
  SELECT user_key, CAST(date_trunc('week', %[2]s) AS DATE) AS cw
  FROM %[1]s
  WHERE event_type = '%[4]s' AND user_key NOT LIKE '%[5]s%%'
  GROUP BY user_key
),
co_in AS (
  SELECT * FROM co WHERE cw >= CAST(? AS DATE) AND cw < CAST(? AS DATE)
)
SELECT CAST(c.cw AS VARCHAR), CAST(date_diff('day', c.cw, CAST(%[3]s AS DATE)) // 7 AS BIGINT) AS wk,
       count(DISTINCT e.user_key)
FROM %[1]s e JOIN co_in c ON e.user_key = c.user_key
WHERE CAST(%[3]s AS DATE) >= c.cw
GROUP BY 1, 2`, warehouse.ResolvedViewName, vietnamTime("min(occurred_at)"), vietnamTime("e.occurred_at"),
		warehouse.EventSignUp, warehouse.AnonUserKeyPrefix)
	wrows, err := r.db.QueryContext(ctx, wq, start, end)
	if err != nil {
		return nil, fmt.Errorf("retention weekly query: %w", err)
	}
	defer wrows.Close()
	active := map[string]map[int64]int64{}
	for wrows.Next() {
		var cw string
		var wk, n int64
		if err := wrows.Scan(&cw, &wk, &n); err != nil {
			return nil, fmt.Errorf("scan retention weekly: %w", err)
		}
		if active[cw] == nil {
			active[cw] = map[int64]int64{}
		}
		active[cw][wk] = n
	}
	if err := wrows.Err(); err != nil {
		return nil, fmt.Errorf("iterate retention weekly: %w", err)
	}
	for i := range out {
		cw, err := time.Parse("2006-01-02", out[i].CohortWeek)
		if err != nil {
			return nil, fmt.Errorf("parse cohort week: %w", err)
		}
		for k := int64(0); k < maxWeeklyBuckets; k++ {
			if cw.AddDate(0, 0, int(k+1)*7).After(vietnamNow) {
				break
			}
			out[i].WeeklyActive = append(out[i].WeeklyActive, active[out[i].CohortWeek][k])
		}
	}
	return out, nil
}

func (r *DuckDBRepository) ExperimentReadout(ctx context.Context, flag string, from, to time.Time, windowDays int) ([]ExperimentRow, error) {
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
WITH first_exp AS (
  SELECT user_key, json_extract_string(properties, '$.variant') AS variant, occurred_at AS fe
  FROM %[1]s
  WHERE event_type = '%[3]s'
    AND json_extract_string(properties, '$.flag') = ?
    AND occurred_at >= ? AND occurred_at <= ?
  QUALIFY row_number() OVER (PARTITION BY user_key ORDER BY occurred_at, event_id) = 1
)
SELECT f.variant, count(*) AS exposed,
       count(*) FILTER (WHERE EXISTS (
         SELECT 1 FROM %[2]s o
         WHERE o.buyer_id = f.user_key
           AND o.occurred_at >= f.fe AND o.occurred_at <= f.fe + to_days(CAST(? AS INTEGER)))) AS converted
FROM first_exp f
WHERE f.variant IS NOT NULL AND f.variant <> '%[4]s'
GROUP BY f.variant
ORDER BY f.variant`, warehouse.ResolvedViewName, warehouse.OrderFactsNetViewName,
		warehouse.EventExperimentExposure, unassignedVariant)
	rows, err := r.db.QueryContext(ctx, q, flag, from.UTC(), to.UTC(), windowDays)
	if err != nil {
		return nil, fmt.Errorf("experiment readout query: %w", err)
	}
	defer rows.Close()
	var out []ExperimentRow
	for rows.Next() {
		var e ExperimentRow
		if err := rows.Scan(&e.Variant, &e.Exposed, &e.Converted); err != nil {
			return nil, fmt.Errorf("scan experiment readout: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate experiment readout: %w", err)
	}
	return out, nil
}

func (r *DuckDBRepository) AiSurfaceReport(ctx context.Context, from, to time.Time) ([]AiSurfaceRow, error) {
	//nolint:gosec // only fixed identifiers are interpolated
	q := fmt.Sprintf(`
SELECT json_extract_string(properties, '$.surface') AS surface, COALESCE(model_version, '') AS mv,
  count(*) FILTER (WHERE json_extract_string(properties, '$.action') = '%[3]s'),
  count(*) FILTER (WHERE json_extract_string(properties, '$.action') = '%[4]s'),
  count(*) FILTER (WHERE json_extract_string(properties, '$.action') = '%[5]s'),
  count(*) FILTER (WHERE json_extract_string(properties, '$.action') = '%[6]s')
FROM %[1]s
WHERE event_type = '%[2]s' AND occurred_at >= ? AND occurred_at <= ?
  AND json_extract_string(properties, '$.action') IN ('%[3]s','%[4]s','%[5]s','%[6]s')
  AND COALESCE(json_extract_string(properties, '$.surface'), '') <> ''
GROUP BY 1, 2
ORDER BY 1, 2`, warehouse.ResolvedViewName, warehouse.EventAiInteraction,
		enumtext.Of(analyticsv1.AiAction_AI_ACTION_SHOWN), enumtext.Of(analyticsv1.AiAction_AI_ACTION_ACCEPTED),
		enumtext.Of(analyticsv1.AiAction_AI_ACTION_EDITED), enumtext.Of(analyticsv1.AiAction_AI_ACTION_DISMISSED))
	rows, err := r.db.QueryContext(ctx, q, from.UTC(), to.UTC())
	if err != nil {
		return nil, fmt.Errorf("ai surface report query: %w", err)
	}
	defer rows.Close()
	var out []AiSurfaceRow
	for rows.Next() {
		var a AiSurfaceRow
		if err := rows.Scan(&a.Surface, &a.ModelVersion, &a.Shown, &a.Accepted, &a.Edited, &a.Dismissed); err != nil {
			return nil, fmt.Errorf("scan ai surface report: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ai surface report: %w", err)
	}
	return out, nil
}

var (
	_ RetentionRepository  = (*DuckDBRepository)(nil)
	_ ExperimentRepository = (*DuckDBRepository)(nil)
	_ AiSurfaceRepository  = (*DuckDBRepository)(nil)
)
