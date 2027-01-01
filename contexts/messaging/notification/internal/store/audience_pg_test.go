package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type statement struct {
	sql  string
	args []any
}

type recordingQuerier struct {
	*pgxpool.Pool
	statements []statement
}

func (r *recordingQuerier) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	r.statements = append(r.statements, statement{sql, args})
	return r.Pool.Exec(ctx, sql, args...)
}

func (r *recordingQuerier) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	r.statements = append(r.statements, statement{sql, args})
	return r.Pool.Query(ctx, sql, args...)
}

func (r *recordingQuerier) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	r.statements = append(r.statements, statement{sql, args})
	return r.Pool.QueryRow(ctx, sql, args...)
}

func planOf(t *testing.T, pool *pgxpool.Pool, s statement) string {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, "EXPLAIN "+s.sql, s.args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	return plan.String()
}

func TestOneInboxStaysFast(t *testing.T) {
	pool, owner := notifDBWithOwner(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO notifications (id, user_id, title, body, type, link_url, is_read, created_at, audience)
		SELECT 'perf-' || g, CASE WHEN g <= 10000 THEN 'heavy' ELSE 'other-' || (g % 500) END, '', '', 1, '', false,
		       now() - (g || ' seconds')::interval, 1 + g % 2
		FROM generate_series(1, 50000) g`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := owner.Exec(ctx, `ANALYZE notifications`); err != nil {
		t.Fatal(err)
	}
	q := &recordingQuerier{Pool: pool}
	repo := store.NewNotifications(q)
	seller := notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER

	measure := func(name string, fn func() error) {
		t.Helper()
		lat := make([]time.Duration, 0, 200)
		for range 200 {
			start := time.Now()
			if err := fn(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			lat = append(lat, time.Since(start))
		}
		if got := p95(lat); got >= 100*time.Millisecond {
			t.Fatalf("%s p95 = %v, want < 100ms", name, got)
		}
		for _, s := range q.statements[:min(len(q.statements), 3)] {
			if plan := planOf(t, pool, s); !strings.Contains(plan, "idx_notifications_user_audience") {
				t.Errorf("%s reads the other audience too:\n%s", name, plan)
			}
		}
		q.statements = nil
	}
	measure("ListNotifications", func() error {
		_, _, err := repo.ListNotifications(ctx, "heavy", seller, 20, 0)
		return err
	})
	measure("GetUnreadCount", func() error {
		_, err := repo.GetUnreadCount(ctx, "heavy", seller)
		return err
	})
	measure("MarkAsRead", func() error { return repo.MarkAsRead(ctx, "", "heavy", seller) })
}
