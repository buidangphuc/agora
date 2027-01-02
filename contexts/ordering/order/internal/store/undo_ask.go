package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

var ErrUndoNotRepeatable = errors.New("the undo has no stored event to send again")

type UndoQuestion struct {
	UndoID, OrderID string
	Body            []byte
	Ask             int32
	MoneyState      orderv1.UndoMoneyState
	CashRuled       bool
	AskedAt         time.Time
}

type UndoRepeatOutboxBuilder func(UndoQuestion) (outbox.Row, error)

func WithUndoRepeatOutbox(b UndoRepeatOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.undoRepeatOutbox = b }
}

type UndoState struct {
	ID, OrderID string
	Booking     paymentv1.UndoBookingState
	Code        string
	Repeatable  bool
}

type askedUndo struct {
	question                      UndoQuestion
	booking, borneBy, money, code string
	nextAsk                       *time.Time
}

const askedUndoSQL = `SELECT id, order_id, decided_event, ask_count, money_state, booking_state, borne_by, answer_code, next_ask_at, ruled_at IS NOT NULL
	FROM order_undos WHERE id = $1`

func scanAskedUndo(row pgx.Row, u *askedUndo) error {
	if err := row.Scan(&u.question.UndoID, &u.question.OrderID, &u.question.Body, &u.question.Ask, &u.money, &u.booking, &u.borneBy, &u.code, &u.nextAsk, &u.question.CashRuled); err != nil {
		return err
	}
	u.question.MoneyState, _ = enumtext.Parse[orderv1.UndoMoneyState](u.money)
	return nil
}

func (u askedUndo) askAfter(now time.Time) *time.Time {
	var wait time.Duration
	switch {
	case u.booking == enumtext.Of(paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING),
		u.borneBy == enumtext.Of(orderv1.UndoBearer_UNDO_BEARER_AGORA) && u.question.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE:
		wait = askAgainHourly
	case u.question.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY,
		u.question.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK:
		wait = askAgainForTransfer
	default:
		return nil
	}
	next := now.Add(wait)
	return &next
}

func (r *PostgresOrderRepository) askTx(ctx context.Context, tx pgx.Tx, u askedUndo, now time.Time, next *time.Time) error {
	q := u.question
	q.Ask++
	q.AskedAt = now
	row, err := r.undoRepeatOutbox(q)
	if err != nil {
		return fmt.Errorf("build undo money repeated outbox row: %w", err)
	}
	if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE order_undos SET ask_count = $2, next_ask_at = $3 WHERE id = $1`, q.UndoID, q.Ask, next); err != nil {
		return fmt.Errorf("count the question about undo %q: %w", q.UndoID, err)
	}
	return nil
}

func (r *PostgresOrderRepository) AskUndosAgain(ctx context.Context, now time.Time, limit int) (int, error) {
	if r.undoRepeatOutbox == nil {
		return 0, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM order_undos WHERE next_ask_at <= $1 AND decided_event <> ''
		ORDER BY next_ask_at, id LIMIT $2`, now, limit)
	if err != nil {
		return 0, fmt.Errorf("list undos to ask about: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("list undos to ask about: %w", err)
	}
	asked := 0
	var failed []error
	for _, id := range ids {
		sent, err := r.askIfDue(ctx, id, now)
		if err != nil {
			failed = append(failed, fmt.Errorf("ask about undo %q: %w", id, err))
		}
		if sent {
			asked++
		}
	}
	return asked, errors.Join(failed...)
}

func (r *PostgresOrderRepository) askIfDue(ctx context.Context, id string, now time.Time) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u askedUndo
	err = scanAskedUndo(tx.QueryRow(ctx, askedUndoSQL+` AND next_ask_at <= $2 FOR UPDATE SKIP LOCKED`, id, now), &u)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock: %w", err)
	}
	if err := r.askTx(ctx, tx, u, now, u.askAfter(now)); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit tx: %w", err)
	}
	return true, nil
}

func (r *PostgresOrderRepository) GetUndoState(ctx context.Context, undoID string) (UndoState, error) {
	var u askedUndo
	err := scanAskedUndo(r.pool.QueryRow(ctx, askedUndoSQL, undoID), &u)
	if errors.Is(err, pgx.ErrNoRows) {
		return UndoState{}, ErrUndoNotFound
	}
	if err != nil {
		return UndoState{}, fmt.Errorf("read undo %q: %w", undoID, err)
	}
	booking, _ := enumtext.Parse[paymentv1.UndoBookingState](u.booking)
	return UndoState{ID: undoID, OrderID: u.question.OrderID, Booking: booking, Code: u.code, Repeatable: len(u.question.Body) > 0}, nil
}

func (r *PostgresOrderRepository) RetryUndo(ctx context.Context, undoID string, by By, now time.Time) (paymentv1.UndoBookingState, error) {
	const none = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_UNSPECIFIED
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return none, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u askedUndo
	err = scanAskedUndo(tx.QueryRow(ctx, askedUndoSQL+` FOR UPDATE`, undoID), &u)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, ErrUndoNotFound
	}
	if err != nil {
		return none, fmt.Errorf("lock undo %q: %w", undoID, err)
	}
	if len(u.question.Body) == 0 || r.undoRepeatOutbox == nil {
		return none, ErrUndoNotRepeatable
	}
	booking, _ := enumtext.Parse[paymentv1.UndoBookingState](u.booking)
	next := u.nextAsk
	if booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING {
		if _, err := tx.Exec(ctx, `UPDATE order_undos SET booking_state_at = $2, updated_at = $2 WHERE id = $1`, undoID, now); err != nil {
			return none, fmt.Errorf("restart the wait of undo %q: %w", undoID, err)
		}
	}
	if booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED {
		booking = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING
		if err := r.reopenUndo(ctx, tx, undoID, by, now); err != nil {
			return none, err
		}
	}
	if booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING {
		at := now.Add(askAgainAfter)
		next = &at
	}
	if err := r.askTx(ctx, tx, u, now, next); err != nil {
		return none, err
	}
	if err := tx.Commit(ctx); err != nil {
		return none, fmt.Errorf("commit tx: %w", err)
	}
	return booking, nil
}

func (r *PostgresOrderRepository) reopenUndo(ctx context.Context, tx pgx.Tx, undoID string, by By, now time.Time) error {
	var before Undo
	if err := scanUndo(tx.QueryRow(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE id = $1`, undoID), &before); err != nil {
		return fmt.Errorf("read undo %q: %w", undoID, err)
	}
	if err := attachCashHolds(ctx, tx, &before); err != nil {
		return err
	}
	after := before
	after.Booking, after.BookingAt = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING, now
	if _, err := tx.Exec(ctx, `UPDATE order_undos SET booking_state = $2, booking_state_at = $3, updated_at = $3 WHERE id = $1`,
		undoID, enumtext.Of(after.Booking), now); err != nil {
		return fmt.Errorf("reopen undo %q: %w", undoID, err)
	}
	o, err := stageOrder(ctx, tx, before.OrderID)
	if err != nil {
		return err
	}
	return stageWriter{r.outbox, r.stageOutbox}.writeStageChange(ctx, tx, before, after, o, by, now)
}
