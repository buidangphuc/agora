package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/audit"
)

func NewEventID() string { return "audit_" + uuid.NewString() }

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres { return &Postgres{pool: pool} }

func (r *Postgres) Append(ctx context.Context, ev audit.Event) (audit.Event, error) {
	if ev.ID == "" {
		ev.ID = NewEventID()
	}
	meta := ev.Metadata
	if meta == nil {
		meta = map[string]string{}
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return audit.Event{}, err
	}
	const q = `
		INSERT INTO audit_events (id, actor_id, action, target_type, target_id, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		RETURNING created_at`
	var created time.Time
	if err := r.pool.QueryRow(ctx, q, ev.ID, ev.ActorID, ev.Action, ev.TargetType, ev.TargetID, raw).Scan(&created); err != nil {
		return audit.Event{}, err
	}
	ev.Metadata = meta
	ev.CreatedAt = created
	return ev, nil
}

func (r *Postgres) EraseNotes(ctx context.Context, userID string) (int64, error) {
	const q = `
		UPDATE audit_events a SET metadata = jsonb_set(a.metadata, ARRAY[n.key], '""')
		FROM (VALUES ($2, 'note'), ($3, 'note'), ($4, 'reason'), ($5, 'reason'), ($6, 'resolution'),
			($7, 'resolution_note'), ($8, 'note')) AS n(action, key)
		WHERE a.action = n.action AND a.metadata->>n.key <> ''
			AND ((a.action = $2 AND a.target_id = $1)
				OR (a.action = $3 AND a.metadata->>'seller_id' = $1)
				OR $1 = ANY(string_to_array(a.metadata->>'about_user_ids', ',')))`
	tag, err := r.pool.Exec(ctx, q, userID, auditx.ActionUserSetStatus, auditx.ActionListingModerate, auditx.ActionReviewHide,
		auditx.ActionReviewUnhide, auditx.ActionDisputeResolve, auditx.ActionReportResolve, auditx.ActionReferralRewardResolve)
	if err != nil {
		return 0, fmt.Errorf("erase audit notes: %w", err)
	}
	const reporter = `
		UPDATE audit_events SET metadata = jsonb_set(metadata - $3::text, '{resolution_note}', '""')
		WHERE action = $2 AND metadata->>$3::text = $1`
	named, err := r.pool.Exec(ctx, reporter, userID, auditx.ActionReportResolve, auditx.MetadataErasureReporterID)
	if err != nil {
		return 0, fmt.Errorf("erase audit notes of a reporter: %w", err)
	}
	return tag.RowsAffected() + named.RowsAffected(), nil
}

func (r *Postgres) ForgetReporters(ctx context.Context, cutoff time.Time) (int64, error) {
	const q = `
		UPDATE audit_events SET metadata = metadata - $2::text
		WHERE action = $1 AND created_at < $3 AND metadata->>$2::text IS NOT NULL`
	tag, err := r.pool.Exec(ctx, q, auditx.ActionReportResolve, auditx.MetadataErasureReporterID, cutoff)
	if err != nil {
		return 0, fmt.Errorf("forget reporters: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *Postgres) Query(ctx context.Context, f audit.Filter) ([]audit.Event, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where += fmt.Sprintf(" AND "+cond, len(args))
	}
	if f.ActorID != "" {
		add("actor_id = $%d", f.ActorID)
	}
	if f.TargetType != "" {
		add("target_type = $%d", f.TargetType)
	}
	if f.TargetID != "" {
		add("target_id = $%d", f.TargetID)
	}
	if f.Action != "" {
		add("action = $%d", f.Action)
	}
	if !f.CreatedAfter.IsZero() {
		add("created_at >= $%d", f.CreatedAfter)
	}
	if !f.CreatedBefore.IsZero() {
		add("created_at < $%d", f.CreatedBefore)
	}

	var total int64
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM audit_events "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := f.Limit
	if limit <= 0 {
		limit = audit.DefaultPageSize
	}
	offset := max(f.Offset, 0)
	pageArgs := append(append([]any{}, args...), limit, offset)
	q := "SELECT id, actor_id, action, target_type, target_id, metadata, created_at FROM audit_events " +
		where + fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := r.pool.Query(ctx, q, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	events := []audit.Event{}
	for rows.Next() {
		var (
			ev  audit.Event
			raw []byte
		)
		if err := rows.Scan(&ev.ID, &ev.ActorID, &ev.Action, &ev.TargetType, &ev.TargetID, &raw, &ev.CreatedAt); err != nil {
			return nil, 0, err
		}
		ev.Metadata = map[string]string{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &ev.Metadata); err != nil {
				return nil, 0, err
			}
		}
		events = append(events, ev)
	}
	return events, total, rows.Err()
}
