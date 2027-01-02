package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type ReconciliationSubject struct{ Rule, ID string }

type AdjustmentAsked struct {
	Key, SellerID   string
	Amount          int64
	Reason          paymentv1.AdjustmentReason
	CorrectsBatchID string
	Item            ReconciliationSubject
	AlsoSettles     []ReconciliationSubject
	ExpectedBalance int64
	RequestedBy     string
}

type Adjustment struct {
	ID, SellerID, OrderID string
	Amount                int64
	Reason                paymentv1.AdjustmentReason
	CorrectsBatchID       string
	Item                  ReconciliationSubject
	CreatedAt             time.Time
}

type AdjustmentResult struct {
	Adjustment
	AlreadyBooked bool
	Settled       []ReconciliationSubject
}

type ListPosition struct {
	At time.Time
	ID string
}

type CorrectionStore interface {
	TargetExists(ctx context.Context, in AdjustmentAsked) (bool, error)
	CreateAdjustment(ctx context.Context, in AdjustmentAsked) (AdjustmentResult, error)
	ListAdjustments(ctx context.Context, sellerID string, after ListPosition, limit int) ([]Adjustment, int64, error)
	ListOpenDebts(ctx context.Context, after ListPosition, limit int) ([]OpenDebt, int64, error)
	OpenDebtOf(ctx context.Context, sellerID string) (SellerDebt, bool, error)
	ListOpenItems(ctx context.Context, f ItemFilter, after ListPosition, limit int) ([]OpenItem, int64, error)
}

var (
	ErrAdjustmentKeyTaken    = errors.New("the key belongs to another correction")
	ErrAdjustmentTarget      = errors.New("the target of the correction is unknown")
	ErrAdjustmentAlreadyMade = errors.New("this was corrected before")
)

// KindOfReason is the kind of the batch that a correction of this reason writes.
func KindOfReason(r paymentv1.AdjustmentReason) books.Kind {
	switch r {
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID:
		return books.KindRepayment
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF:
		return books.KindWriteOff
	default:
		return books.KindAdjustment
	}
}

func ruleWord(r paymentv1.ReconciliationRule) string { return enumtext.Of(r) }

var (
	RuleSettlementEntry = ruleWord(paymentv1.ReconciliationRule_RECONCILIATION_RULE_SETTLEMENT_ENTRY)
	RuleCodShare        = ruleWord(paymentv1.ReconciliationRule_RECONCILIATION_RULE_COD_SHARE)
	RuleUndoBatch       = ruleWord(paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH)
	RuleOrderZero       = ruleWord(paymentv1.ReconciliationRule_RECONCILIATION_RULE_ORDER_ZERO)
	RulePayoutEntry     = ruleWord(paymentv1.ReconciliationRule_RECONCILIATION_RULE_PAYOUT_ENTRY)
)

// OrderOfSubject is the order of an item, empty for a payout.
func OrderOfSubject(s ReconciliationSubject) string {
	if s.Rule == RulePayoutEntry {
		return ""
	}
	order, _, _ := strings.Cut(s.ID, "/")
	return order
}

// ExplainedBy is the item that a correction of this batch repairs.
func ExplainedBy(b books.Batch) (ReconciliationSubject, bool) {
	switch b.Kind {
	case books.KindSale:
		return ReconciliationSubject{RuleSettlementEntry, b.OrderID}, true
	case books.KindCodSale:
		return ReconciliationSubject{RuleCodShare, b.OrderID}, true
	case books.KindUndo, books.KindCodUndo, books.KindCompensation, books.KindCompensationCash, books.KindCompensationBack:
		return ReconciliationSubject{RuleUndoBatch, b.OrderID + "/" + b.ReferenceID}, true
	case books.KindPayout, books.KindPayoutBack, books.KindPayoutUnclaimed:
		return ReconciliationSubject{RulePayoutEntry, b.ReferenceID}, true
	default:
		return ReconciliationSubject{}, false
	}
}

// SortSubjects orders items by rule and subject.
func SortSubjects(s []ReconciliationSubject) []ReconciliationSubject {
	slices.SortFunc(s, func(a, b ReconciliationSubject) int {
		if c := strings.Compare(a.Rule, b.Rule); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return s
}

// SameRequest says that in asks for the stored correction again; explained is the item of the batch of its target.
func SameRequest(stored Adjustment, items []ReconciliationSubject, in AdjustmentAsked, explained ReconciliationSubject) bool {
	if stored.SellerID != in.SellerID || stored.Amount != in.Amount || stored.Reason != in.Reason ||
		stored.CorrectsBatchID != in.CorrectsBatchID || stored.Item != in.Item {
		return false
	}
	further := func(all []ReconciliationSubject) []ReconciliationSubject {
		return SortSubjects(slices.DeleteFunc(slices.Clone(all), func(s ReconciliationSubject) bool { return s == explained || s == in.Item }))
	}
	return slices.Equal(further(items), further(in.AlsoSettles))
}

type PostgresCorrections struct {
	pool  *pgxpool.Pool
	money *SellerMoney
}

func NewPostgresCorrections(pool *pgxpool.Pool, money *SellerMoney) *PostgresCorrections {
	return &PostgresCorrections{pool: pool, money: money}
}

const adjustmentColumns = `id, seller_id, order_id, amount, reason, COALESCE(corrects_batch_id, ''),
	COALESCE(reconciliation_rule, ''), COALESCE(reconciliation_subject, ''), created_at`

func scanAdjustment(row pgx.Row, a *Adjustment) error {
	var reason string
	if err := row.Scan(&a.ID, &a.SellerID, &a.OrderID, &a.Amount, &reason, &a.CorrectsBatchID, &a.Item.Rule, &a.Item.ID,
		&a.CreatedAt); err != nil {
		return err
	}
	a.Reason, _ = enumtext.Parse[paymentv1.AdjustmentReason](reason)
	return nil
}

func batchByID(ctx context.Context, q DBTX, batchID string) (books.Batch, bool, error) {
	found, err := batchesWhere(ctx, q, `b.batch_id = $1`, batchID)
	if err != nil || len(found) == 0 {
		return books.Batch{}, false, err
	}
	return found[0], true, nil
}

func (c *PostgresCorrections) CreateAdjustment(ctx context.Context, in AdjustmentAsked) (AdjustmentResult, error) {
	var out AdjustmentResult
	err := pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		if err := lockSeller(ctx, tx, in.SellerID); err != nil {
			return err
		}
		stored, found, err := c.stored(ctx, tx, in)
		if err != nil || found {
			out = stored
			return err
		}
		target, debtID, err := c.guard(ctx, tx, in)
		if err != nil {
			return err
		}
		if out, err = insertAdjustment(ctx, tx, in, target, debtID); err != nil {
			return err
		}
		batch := books.CorrectionBatch(KindOfReason(in.Reason), out.ID, in.SellerID, target.orderID, in.Amount)
		if _, err := books.Write(ctx, tx, batch); err != nil {
			return err
		}
		return c.money.AfterEntries(ctx, tx, Entered{SellerID: in.SellerID, Batches: []books.Batch{batch}, Reason: in.Reason})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.ConstraintName {
		case "wallet_adjustments_idempotency_key_key":
			return AdjustmentResult{}, ErrAdjustmentKeyTaken
		case "wallet_adjustments_batch_uidx":
			return AdjustmentResult{}, ErrAdjustmentAlreadyMade
		}
	}
	if err != nil {
		return AdjustmentResult{}, fmt.Errorf("create adjustment: %w", err)
	}
	return out, nil
}

// guard refuses what must not be booked; it gives the target and the debt that the money pays.
func (c *PostgresCorrections) guard(ctx context.Context, tx pgx.Tx, in AdjustmentAsked) (correctionTarget, string, error) {
	var target correctionTarget
	erased, err := AccountErased(ctx, tx, in.SellerID)
	if err != nil {
		return target, "", err
	}
	switch in.Reason {
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING:
		if erased && in.Amount > 0 {
			return target, "", ErrAdjustmentSellerErased
		}
		if target, err = targetOf(ctx, tx, in); err != nil {
			return target, "", err
		}
	case paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF:
		var open bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payout_requests WHERE seller_id = $1 AND status = ANY($2))`,
			in.SellerID, openPayoutStatuses).Scan(&open); err != nil {
			return target, "", fmt.Errorf("find an open payout: %w", err)
		}
		if open {
			return target, "", ErrAdjustmentPayoutOpen
		}
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account = $1 AND owner_id = $2`,
		string(books.Seller), in.SellerID).Scan(&balance); err != nil {
		return target, "", fmt.Errorf("sum the balance: %w", err)
	}
	if balance != in.ExpectedBalance {
		return target, "", &Refused{Cause: ErrAdjustmentBalanceChanged, Facts: map[string]string{"balance": strconv.FormatInt(balance, 10)}}
	}
	debtID := ""
	if in.Reason != paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING {
		row, _, err := c.money.OpenDebtRow(ctx, tx, in.SellerID)
		if err != nil {
			return target, "", err
		}
		if row != nil {
			debtID = row.ID
		}
		switch {
		case in.Reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF && !WithinDebt(balance, in.Amount):
			return target, "", &Refused{Cause: ErrAdjustmentAboveDebt, Facts: map[string]string{"debt": strconv.FormatInt(max(-balance, 0), 10)}}
		case in.Reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID && erased && !WithinDebt(balance, in.Amount):
			return target, "", ErrAdjustmentSellerErased
		}
	}
	return target, debtID, nil
}

func (c *PostgresCorrections) stored(ctx context.Context, tx pgx.Tx, in AdjustmentAsked) (AdjustmentResult, bool, error) {
	var a Adjustment
	err := scanAdjustment(tx.QueryRow(ctx, `SELECT `+adjustmentColumns+` FROM wallet_adjustments WHERE idempotency_key = $1`, in.Key), &a)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdjustmentResult{}, false, nil
	}
	if err != nil {
		return AdjustmentResult{}, false, fmt.Errorf("read the stored key: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT rule, subject_id FROM wallet_adjustment_items WHERE adjustment_id = $1 ORDER BY rule, subject_id`, a.ID)
	if err != nil {
		return AdjustmentResult{}, false, fmt.Errorf("read the settled items: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ReconciliationSubject])
	if err != nil {
		return AdjustmentResult{}, false, fmt.Errorf("read the settled items: %w", err)
	}
	var explained ReconciliationSubject
	if a.CorrectsBatchID != "" {
		b, ok, err := batchByID(ctx, tx, a.CorrectsBatchID)
		if err != nil {
			return AdjustmentResult{}, false, err
		}
		if ok {
			explained, _ = ExplainedBy(b)
		}
	}
	if !SameRequest(a, items, in, explained) {
		return AdjustmentResult{}, false, ErrAdjustmentKeyTaken
	}
	return AdjustmentResult{Adjustment: a, AlreadyBooked: true, Settled: items}, true, nil
}

func insertAdjustment(ctx context.Context, tx pgx.Tx, in AdjustmentAsked, target correctionTarget, debtID string) (AdjustmentResult, error) {
	a := Adjustment{
		ID: uuid.NewString(), SellerID: in.SellerID, OrderID: target.orderID, Amount: in.Amount, Reason: in.Reason,
		CorrectsBatchID: in.CorrectsBatchID, Item: in.Item,
	}
	if err := tx.QueryRow(ctx, `INSERT INTO wallet_adjustments (id, idempotency_key, seller_id, order_id, amount, reason,
			corrects_batch_id, reconciliation_rule, reconciliation_subject, debt_id, requested_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING created_at`,
		a.ID, in.Key, a.SellerID, a.OrderID, a.Amount, enumtext.Of(a.Reason), nullIfEmpty(a.CorrectsBatchID),
		nullIfEmpty(a.Item.Rule), nullIfEmpty(a.Item.ID), nullIfEmpty(debtID), in.RequestedBy).Scan(&a.CreatedAt); err != nil {
		return AdjustmentResult{}, fmt.Errorf("insert adjustment: %w", err)
	}
	var settled []ReconciliationSubject
	for _, it := range target.settles {
		if _, err := tx.Exec(ctx, `INSERT INTO wallet_adjustment_items (adjustment_id, rule, subject_id, ours, theirs)
			VALUES ($1, $2, $3, $4, $5)`, a.ID, it.Rule, it.ID, it.Ours, it.Theirs); err != nil {
			return AdjustmentResult{}, fmt.Errorf("settle an item: %w", err)
		}
		settled = append(settled, it.ReconciliationSubject)
	}
	return AdjustmentResult{Adjustment: a, Settled: SortSubjects(settled)}, nil
}

var lastPosition = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

func (c *PostgresCorrections) ListAdjustments(ctx context.Context, sellerID string, after ListPosition, limit int) ([]Adjustment, int64, error) {
	if after.At.IsZero() {
		after = ListPosition{At: lastPosition}
	}
	count, page := `SELECT COUNT(*) FROM wallet_adjustments`,
		`SELECT `+adjustmentColumns+` FROM wallet_adjustments WHERE (created_at, id) < ($1, $2) ORDER BY created_at DESC, id DESC LIMIT $3`
	countArgs, args := []any{}, []any{after.At, after.ID, limit}
	if sellerID != "" {
		count = `SELECT COUNT(*) FROM wallet_adjustments WHERE seller_id = $1`
		page = `SELECT ` + adjustmentColumns + ` FROM wallet_adjustments
			WHERE seller_id = $4 AND (created_at, id) < ($1, $2) ORDER BY created_at DESC, id DESC LIMIT $3`
		countArgs, args = []any{sellerID}, append(args, sellerID)
	}
	var total int64
	if err := c.pool.QueryRow(ctx, count, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count adjustments: %w", err)
	}
	rows, err := c.pool.Query(ctx, page, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list adjustments: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Adjustment, error) {
		var a Adjustment
		return a, scanAdjustment(row, &a)
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list adjustments: %w", err)
	}
	return out, total, nil
}

var _ CorrectionStore = (*PostgresCorrections)(nil)

var (
	ErrAdjustmentBookingMissing = errors.New("the booking is missing and its event would still write it")
	ErrAdjustmentOtherItemOpen  = errors.New("another item of the order is open")
	ErrAdjustmentPayoutOpen     = errors.New("a payout of this seller is open")
	ErrAdjustmentBalanceChanged = errors.New("the balance changed since it was read")
	ErrAdjustmentAboveDebt      = errors.New("the amount is above the debt")
	ErrAdjustmentSellerErased   = errors.New("the account of this seller is erased")
)

// WithinDebt says that a correction of amount pays at most what a seller with this balance owes.
func WithinDebt(balance, amount int64) bool { return balance < 0 && amount <= -balance }

// IsDebtReason says that the reason has no target but the seller.
func IsDebtReason(reason paymentv1.AdjustmentReason) bool {
	return reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID ||
		reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF
}

func (c *PostgresCorrections) TargetExists(ctx context.Context, in AdjustmentAsked) (bool, error) {
	sql, args := `SELECT EXISTS (SELECT 1 FROM reconciliation_items WHERE rule = $1 AND subject_id = $2)`, []any{in.Item.Rule, in.Item.ID}
	switch {
	case IsDebtReason(in.Reason):
		sql, args = `SELECT EXISTS (SELECT 1 FROM ledger_entries WHERE account = $1 AND owner_id = $2)`, []any{string(books.Seller), in.SellerID}
	case in.CorrectsBatchID != "":
		sql, args = `SELECT EXISTS (SELECT 1 FROM ledger_batches WHERE batch_id = $1)`, []any{in.CorrectsBatchID}
	}
	var found bool
	if err := c.pool.QueryRow(ctx, sql, args...).Scan(&found); err != nil {
		return false, fmt.Errorf("find the target: %w", err)
	}
	return found, nil
}
