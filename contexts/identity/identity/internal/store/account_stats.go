package store

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

const (
	week              = 7 * 24 * time.Hour
	countedAccounts   = `NOT (u.roles && '{admin,labeler,staff}'::text[])`
	personalisationID = "PERSONALIZATION"
)

type AccountWeek struct {
	Week string
	New  int64
}

type AccountStats struct {
	Weeks    []AccountWeek
	Accepted int64
	Refused  int64
	NoAnswer int64
}

func (r *PostgresUserRepository) AccountStats(ctx context.Context, from time.Time, weeks int) (AccountStats, error) {
	monday := vntime.Monday(from)
	start := monday.Add(-vntime.Offset)
	out := AccountStats{Weeks: make([]AccountWeek, weeks)}
	for i := range out.Weeks {
		out.Weeks[i].Week = monday.AddDate(0, 0, 7*i).Format(time.DateOnly)
	}
	rows, err := r.pool.Query(ctx, `SELECT floor(extract(epoch FROM u.created_at - $1) / $3)::int, count(*) FROM users u
		WHERE u.created_at >= $1 AND u.created_at < $2 AND `+countedAccounts+` GROUP BY 1`,
		start, start.Add(time.Duration(weeks)*week), week.Seconds())
	if err != nil {
		return AccountStats{}, fmt.Errorf("count new accounts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var n int64
		if err := rows.Scan(&i, &n); err != nil {
			return AccountStats{}, fmt.Errorf("count new accounts: %w", err)
		}
		out.Weeks[i].New = n
	}
	if err := rows.Err(); err != nil {
		return AccountStats{}, fmt.Errorf("count new accounts: %w", err)
	}
	err = r.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE a.granted), count(*) FILTER (WHERE NOT a.granted), count(*) FILTER (WHERE a.granted IS NULL)
		FROM users u LEFT JOIN (
			SELECT DISTINCT ON (user_id) user_id, granted FROM consents WHERE purpose = $1 ORDER BY user_id, recorded_at DESC, id DESC
		) a ON a.user_id = u.id
		WHERE u.status <> 'deleted' AND `+countedAccounts, personalisationID).Scan(&out.Accepted, &out.Refused, &out.NoAnswer)
	if err != nil {
		return AccountStats{}, fmt.Errorf("count personalisation answers: %w", err)
	}
	return out, nil
}
