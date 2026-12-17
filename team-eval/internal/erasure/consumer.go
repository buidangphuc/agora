package erasure

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"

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

type erased struct {
	eventID string
	user    string
	roles   []string
}

func decode(b []byte) (erased, string, bool) {
	var e erased
	var typ string
	var payload []byte
	if !walk(b, func(num protowire.Number, v []byte) {
		switch num {
		case 1:
			e.eventID = string(v)
		case 2:
			typ = string(v)
		case 7:
			payload = v
		}
	}) {
		return e, "", false
	}
	if typ != userErasedType {
		return e, typ, true
	}
	if !walk(payload, func(num protowire.Number, v []byte) {
		switch num {
		case 1:
			e.user = string(v)
		case 2:
			e.roles = append(e.roles, string(v))
		}
	}) {
		return e, typ, false
	}
	return e, typ, true
}

func walk(b []byte, fn func(protowire.Number, []byte)) bool {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return false
		}
		b = b[n:]
		if typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return false
			}
			fn(num, v)
			b = b[m:]
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return false
		}
		b = b[m:]
	}
	return true
}

func (c *Consumer) Handle(ctx context.Context, rec consume.Record) error {
	e, typ, ok := decode(rec.Value)
	if !ok || (typ == userErasedType && (e.user == "" || e.eventID == "")) {
		c.cfg.Metrics.ErasureMalformed()
		return nil
	}
	if typ != userErasedType {
		return nil
	}
	buyer := len(e.roles) == 0 || slices.Contains(e.roles, buyerRole)
	other := len(e.roles) == 0
	for _, r := range e.roles {
		if r != buyerRole {
			other = true
		}
	}
	tx, err := c.cfg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO eval_erasure_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, e.eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if buyer {
		h := hmac.New(sha256.New, []byte(c.cfg.UserHMACKey))
		h.Write([]byte(e.user))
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
			UNION SELECT trace_id FROM eval_labels WHERE source = 'buyer_thumb' AND labeler_id = $2`, uh, e.user)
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
		if _, err := tx.Exec(ctx, `DELETE FROM eval_pending_feedback WHERE principal_id = $1`, e.user); err != nil {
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
		if _, err := tx.Exec(ctx, `UPDATE eval_labels SET labeler_id = $2 WHERE labeler_id = $1 AND source <> 'buyer_thumb'`, e.user, tomb); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eval_tasks SET labeler_id = $2 WHERE labeler_id = $1`, e.user, tomb); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eval_labeler_weights SET labeler_id = $2 WHERE labeler_id = $1`, e.user, tomb); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	_ = store.DrainScorePurgeQueue(ctx, c.cfg.Pool, c.cfg.Scores)
	return nil
}
