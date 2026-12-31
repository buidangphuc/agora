package erasure

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

const buyerRole = "buyer"

type erasureTx struct {
	tx        pgx.Tx
	user      string
	hmacKey   string
	userHMAC  string
	traces    []string
	pseudonym string
}

type erasureStep struct {
	name string
	run  func(*erasureTx, context.Context) error
}

var buyerSteps = []erasureStep{
	{"lock_buyer", (*erasureTx).lockBuyer},
	{"write_tombstone", (*erasureTx).writeTombstone},
	{"collect_traces", (*erasureTx).collectTraces},
	{"delete_feedback", (*erasureTx).deleteFeedback},
	{"delete_behaviour", (*erasureTx).deleteBehaviour},
	{"delete_pending_votes", (*erasureTx).deletePendingVotes},
	{"queue_score_purge", (*erasureTx).queueScorePurge},
	{"delete_trace_data", (*erasureTx).deleteTraceData},
}

var labelerSteps = []erasureStep{
	{"new_pseudonym", (*erasureTx).newPseudonym},
	{"anonymise_labels", (*erasureTx).anonymiseLabels},
	{"anonymise_tasks", (*erasureTx).anonymiseTasks},
	{"anonymise_weights", (*erasureTx).anonymiseWeights},
}

func (c *Consumer) erase(ctx context.Context, eventID, user string, roles []string) error {
	tx, err := c.cfg.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin erasure: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	claimed, err := claimEvent(ctx, tx, eventID)
	if err != nil {
		return fmt.Errorf("erasure step claim_event: %w", err)
	}
	if !claimed {
		return nil
	}
	r := &erasureTx{tx: tx, user: user, hmacKey: c.cfg.UserHMACKey}
	for _, step := range stepsFor(roles) {
		if err := step.run(r, ctx); err != nil {
			return fmt.Errorf("erasure step %s: %w", step.name, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit erasure: %w", err)
	}
	_ = store.DrainScorePurgeQueue(ctx, c.cfg.Pool, c.cfg.Scores)
	return nil
}

func stepsFor(roles []string) []erasureStep {
	var steps []erasureStep
	if len(roles) == 0 || slices.Contains(roles, buyerRole) {
		steps = append(steps, buyerSteps...)
	}
	if len(roles) == 0 || slices.ContainsFunc(roles, func(r string) bool { return r != buyerRole }) {
		steps = append(steps, labelerSteps...)
	}
	return steps
}

func claimEvent(ctx context.Context, tx pgx.Tx, eventID string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO eval_erasure_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, eventID)
	return err == nil && tag.RowsAffected() > 0, err
}

func (r *erasureTx) lockBuyer(ctx context.Context) error {
	h := hmac.New(sha256.New, []byte(r.hmacKey))
	h.Write([]byte(r.user))
	r.userHMAC = hex.EncodeToString(h.Sum(nil))
	return store.LockUserForErasure(ctx, r.tx, r.userHMAC)
}

func (r *erasureTx) writeTombstone(ctx context.Context) error {
	return r.exec(ctx, `INSERT INTO eval_erased_users (user_hmac) VALUES ($1) ON CONFLICT DO NOTHING`, r.userHMAC)
}

func (r *erasureTx) collectTraces(ctx context.Context) error {
	rows, err := r.tx.Query(ctx, `SELECT trace_id FROM eval_trace_snapshots WHERE user_hmac = $1
		UNION SELECT trace_id FROM eval_review_items WHERE user_hmac = $1
		UNION SELECT s.trace_id FROM eval_trace_snapshots s
		JOIN (SELECT request_id FROM eval_buyer_feedback WHERE user_hmac = $1
		      UNION SELECT request_id FROM eval_behaviour WHERE user_hmac = $1) r ON r.request_id = s.request_id
		UNION SELECT trace_id FROM eval_labels WHERE source = $3 AND labeler_id = $2`, r.userHMAC, r.user, code.SourceBuyerThumb)
	if err != nil {
		return err
	}
	r.traces, err = pgx.CollectRows(rows, pgx.RowTo[string])
	return err
}

func (r *erasureTx) deleteFeedback(ctx context.Context) error {
	return r.exec(ctx, `DELETE FROM eval_buyer_feedback WHERE user_hmac = $1`, r.userHMAC)
}

func (r *erasureTx) deleteBehaviour(ctx context.Context) error {
	return r.exec(ctx, `DELETE FROM eval_behaviour WHERE user_hmac = $1`, r.userHMAC)
}

func (r *erasureTx) deletePendingVotes(ctx context.Context) error {
	return r.exec(ctx, `DELETE FROM eval_pending_feedback WHERE principal_id = $1`, r.user)
}

func (r *erasureTx) queueScorePurge(ctx context.Context) error {
	return store.EnqueueScorePurge(ctx, r.tx, r.traces)
}

func (r *erasureTx) deleteTraceData(ctx context.Context) error {
	return store.DeleteTraceData(ctx, r.tx, r.traces)
}

func (r *erasureTx) newPseudonym(context.Context) error {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	r.pseudonym = "erased-" + hex.EncodeToString(raw[:])
	return nil
}

func (r *erasureTx) anonymiseLabels(ctx context.Context) error {
	return r.exec(ctx, `UPDATE eval_labels SET labeler_id = $2 WHERE labeler_id = $1 AND source <> $3`, r.user, r.pseudonym, code.SourceBuyerThumb)
}

func (r *erasureTx) anonymiseTasks(ctx context.Context) error {
	return r.exec(ctx, `UPDATE eval_tasks SET labeler_id = $2 WHERE labeler_id = $1`, r.user, r.pseudonym)
}

func (r *erasureTx) anonymiseWeights(ctx context.Context) error {
	return r.exec(ctx, `UPDATE eval_labeler_weights SET labeler_id = $2 WHERE labeler_id = $1`, r.user, r.pseudonym)
}

func (r *erasureTx) exec(ctx context.Context, sql string, args ...any) error {
	_, err := r.tx.Exec(ctx, sql, args...)
	return err
}
