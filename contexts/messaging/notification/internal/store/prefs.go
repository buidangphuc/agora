package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type Prefs struct{ q Querier }

func NewPrefs(q Querier) *Prefs { return &Prefs{q: q} }

func (r *Prefs) Get(ctx context.Context, userID string) (*notificationv1.NotificationPrefs, error) {
	var raw []byte
	err := r.q.QueryRow(ctx, `
		SELECT prefs
		FROM notification_prefs
		WHERE user_id = $1`, userID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPrefsNotFound
	}
	if err != nil {
		return nil, err
	}
	typeEnabled := map[string]bool{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &typeEnabled); err != nil {
			return nil, err
		}
	}
	return &notificationv1.NotificationPrefs{TypeEnabled: typeEnabled}, nil
}

func (r *Prefs) Upsert(ctx context.Context, userID string, prefs *notificationv1.NotificationPrefs) (*notificationv1.NotificationPrefs, error) {
	raw, err := json.Marshal(prefs.GetTypeEnabled())
	if err != nil {
		return nil, err
	}
	const q = `
		INSERT INTO notification_prefs (user_id, prefs, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (user_id)
		DO UPDATE SET prefs = EXCLUDED.prefs, updated_at = NOW()`
	if _, err := r.q.Exec(ctx, q, userID, raw); err != nil {
		return nil, err
	}
	te := make(map[string]bool, len(prefs.GetTypeEnabled()))
	for k, v := range prefs.GetTypeEnabled() {
		te[k] = v
	}
	return &notificationv1.NotificationPrefs{TypeEnabled: te}, nil
}
