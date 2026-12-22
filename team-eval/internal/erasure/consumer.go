package erasure

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"

	eventsv1 "github.com/buidangphuc/team-eval/generated/platform/events/v1"
	identityv1 "github.com/buidangphuc/team-eval/generated/platform/identity/v1"
	"github.com/buidangphuc/team-eval/internal/langfuse"
	"github.com/buidangphuc/team-eval/internal/metrics"
	"github.com/buidangphuc/team-eval/internal/store"
)

const (
	userErasedType = "platform.identity.v1.UserErased"
	buyerRole      = "buyer"
)

type Config struct {
	Pool        *pgxpool.Pool
	Scores      langfuse.API
	UserHMACKey string
	Metrics     *metrics.Metrics
}

type Consumer struct{ cfg Config }

func New(cfg Config) *Consumer { return &Consumer{cfg: cfg} }

func decode(b []byte) (string, *identityv1.UserErased, error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(b, &env); err != nil {
		return "", nil, fmt.Errorf("unmarshal envelope: %w", err)
	}
	if env.GetType() != userErasedType {
		return "", nil, nil
	}
	var ev identityv1.UserErased
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return "", nil, fmt.Errorf("unmarshal UserErased: %w", err)
	}
	if env.GetEventId() == "" {
		return "", nil, errors.New("UserErased has no event id")
	}
	if ev.GetUserId() == "" {
		return "", nil, errors.New("UserErased has no user id")
	}
	return env.GetEventId(), &ev, nil
}

func (c *Consumer) Handle(ctx context.Context, rec consume.Record) error {
	eventID, ev, err := decode(rec.Value)
	if err != nil {
		c.cfg.Metrics.ErasureMalformed()
		return consume.Permanent(err)
	}
	if ev == nil {
		return nil
	}
	user, roles := ev.GetUserId(), ev.GetRoles()
	buyer := len(roles) == 0 || slices.Contains(roles, buyerRole)
	other := len(roles) == 0
	for _, r := range roles {
		if r != buyerRole {
			other = true
		}
	}
	tx, err := c.cfg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO eval_erasure_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if buyer {
		h := hmac.New(sha256.New, []byte(c.cfg.UserHMACKey))
		h.Write([]byte(user))
		uh := hex.EncodeToString(h.Sum(nil))
		if err := store.LockUserForErasure(ctx, tx, uh); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eval_erased_users (user_hmac) VALUES ($1) ON CONFLICT DO NOTHING`, uh); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT trace_id FROM eval_trace_snapshots WHERE user_hmac = $1
			UNION SELECT trace_id FROM eval_review_items WHERE user_hmac = $1
			UNION SELECT s.trace_id FROM eval_trace_snapshots s
			JOIN (SELECT request_id FROM eval_buyer_feedback WHERE user_hmac = $1
			      UNION SELECT request_id FROM eval_behaviour WHERE user_hmac = $1) r ON r.request_id = s.request_id
			UNION SELECT trace_id FROM eval_labels WHERE source = 'buyer_thumb' AND labeler_id = $2`, uh, user)
		if err != nil {
			return err
		}
		var traces []string
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err != nil {
				rows.Close()
				return err
			}
			traces = append(traces, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM eval_buyer_feedback WHERE user_hmac = $1`, uh); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM eval_behaviour WHERE user_hmac = $1`, uh); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM eval_pending_feedback WHERE principal_id = $1`, user); err != nil {
			return err
		}
		if err := store.EnqueueScorePurge(ctx, tx, traces); err != nil {
			return err
		}
		if err := store.DeleteTraceData(ctx, tx, traces); err != nil {
			return err
		}
	}
	if other {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return err
		}
		tomb := "erased-" + hex.EncodeToString(raw[:])
		if _, err := tx.Exec(ctx, `UPDATE eval_labels SET labeler_id = $2 WHERE labeler_id = $1 AND source <> 'buyer_thumb'`, user, tomb); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eval_tasks SET labeler_id = $2 WHERE labeler_id = $1`, user, tomb); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eval_labeler_weights SET labeler_id = $2 WHERE labeler_id = $1`, user, tomb); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_ = store.DrainScorePurgeQueue(ctx, c.cfg.Pool, c.cfg.Scores)
	return nil
}
