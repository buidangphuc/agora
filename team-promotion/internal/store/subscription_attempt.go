package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type ChargeAttempt struct {
	PlanID    string
	PeriodSeq int64
	Amount    int64
}

func (t *pgSubscriptionTx) Attempt(ctx context.Context) (ChargeAttempt, bool, error) {
	var a ChargeAttempt
	err := t.tx.QueryRow(ctx,
		`SELECT attempt_plan_id, attempt_period_seq, attempt_amount FROM seller_subscriptions
		 WHERE seller_id = $1 AND attempt_plan_id IS NOT NULL FOR UPDATE`, t.sellerID).
		Scan(&a.PlanID, &a.PeriodSeq, &a.Amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return ChargeAttempt{}, false, nil
	}
	if err != nil {
		return ChargeAttempt{}, false, fmt.Errorf("read charge attempt: %w", err)
	}
	return a, true, nil
}

func (t *pgSubscriptionTx) SetAttempt(ctx context.Context, a ChargeAttempt) error {
	if _, err := t.tx.Exec(ctx,
		`UPDATE seller_subscriptions SET attempt_plan_id = $2, attempt_period_seq = $3, attempt_amount = $4
		 WHERE seller_id = $1`, t.sellerID, a.PlanID, a.PeriodSeq, a.Amount); err != nil {
		return fmt.Errorf("store charge attempt: %w", err)
	}
	return nil
}

func (t *pgSubscriptionTx) ClearAttempt(ctx context.Context) error {
	if _, err := t.tx.Exec(ctx,
		`UPDATE seller_subscriptions SET attempt_plan_id = NULL, attempt_period_seq = NULL, attempt_amount = NULL
		 WHERE seller_id = $1 AND attempt_plan_id IS NOT NULL`, t.sellerID); err != nil {
		return fmt.Errorf("clear charge attempt: %w", err)
	}
	return nil
}
