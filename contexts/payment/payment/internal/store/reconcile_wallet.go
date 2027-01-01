package store

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// SettledItem is a correction of an item; without Stored it names a batch that explains the item.
type SettledItem struct {
	AdjustmentID, Rule, SubjectID, Ours, Theirs, SellerID string
	Stored                                                bool
	Amount                                                int64
}

// ItemAmount is what the wallet of a seller lacks for one difference.
type ItemAmount struct {
	Rule, SubjectID, Ours, Theirs, SellerID, OrderID string
	Amount                                           int64
}

// Now is the clock of the database.
func (b *ReconcileBooks) Now(ctx context.Context) (time.Time, error) {
	var now time.Time
	if err := b.pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return now, fmt.Errorf("read the clock: %w", err)
	}
	return now, nil
}

// SaveAmounts replaces the stored amounts with those of the run that started at startedAt, and stores what it settles.
func (b *ReconcileBooks) SaveAmounts(ctx context.Context, startedAt time.Time, amounts []ItemAmount, settled []SettledItem) error {
	err := pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
		for _, s := range settled {
			if _, err := tx.Exec(ctx, `INSERT INTO wallet_adjustment_items (adjustment_id, rule, subject_id, ours, theirs)
				VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, s.AdjustmentID, s.Rule, s.SubjectID, s.Ours, s.Theirs); err != nil {
				return err
			}
		}
		for _, a := range amounts {
			if _, err := tx.Exec(ctx, `INSERT INTO reconciliation_amounts
					(rule, subject_id, ours, theirs, seller_id, order_id, amount, compared_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (rule, subject_id) DO UPDATE SET ours = EXCLUDED.ours,
					theirs = EXCLUDED.theirs, seller_id = EXCLUDED.seller_id, order_id = EXCLUDED.order_id, amount = EXCLUDED.amount,
					compared_at = EXCLUDED.compared_at`,
				a.Rule, a.SubjectID, a.Ours, a.Theirs, a.SellerID, a.OrderID, a.Amount, startedAt); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `DELETE FROM reconciliation_amounts WHERE compared_at <> $1`, startedAt)
		return err
	})
	if err != nil {
		return fmt.Errorf("store the amounts: %w", err)
	}
	return nil
}

// SettledItems returns the corrections of the items named by rules and subjects, oldest first. Amount is what the
// correction and every correction of it booked, each counted once for an item.
func (b *ReconcileBooks) SettledItems(ctx context.Context, rules, subjects []string) ([]SettledItem, error) {
	var out []SettledItem
	err := b.atOneMoment(ctx, func(tx pgx.Tx) error {
		stored, err := collect[SettledItem](ctx, tx, "settled items", `SELECT w.id, s.rule, s.subject_id, s.ours, s.theirs, w.seller_id,
				true, 0::bigint
			FROM unnest($1::text[], $2::text[]) q(rule, subject_id)
			JOIN wallet_adjustment_items s USING (rule, subject_id) JOIN wallet_adjustments w ON w.id = s.adjustment_id`, rules, subjects)
		if err != nil {
			return err
		}
		named, err := namingCorrections(ctx, tx, rules, subjects)
		if err != nil {
			return err
		}
		out, err = withAmounts(ctx, tx, stored, named)
		return err
	})
	return out, err
}

func namingCorrections(ctx context.Context, tx pgx.Tx, rules, subjects []string) ([]SettledItem, error) {
	asked := make(map[ReconciliationSubject]bool, len(rules))
	var orders, payouts []string
	for i, rule := range rules {
		s := ReconciliationSubject{rule, subjects[i]}
		asked[s] = true
		if order := OrderOfSubject(s); order != "" {
			orders = append(orders, order)
		} else {
			payouts = append(payouts, books.PayoutBatch(s.ID, "", 0).ID, books.PayoutBackBatch(s.ID, "", 0).ID)
		}
	}
	batches, err := batchesWhere(ctx, tx, `(b.order_id <> '' AND b.order_id = ANY($1)) OR b.batch_id = ANY($2)`, orders, payouts)
	if err != nil {
		return nil, err
	}
	explained := map[string]ReconciliationSubject{}
	var ids []string
	for _, batch := range batches {
		if s, ok := ExplainedBy(batch); ok && asked[s] {
			explained[batch.ID] = s
			ids = append(ids, batch.ID)
		}
	}
	rows, err := tx.Query(ctx, `SELECT id, seller_id, corrects_batch_id FROM wallet_adjustments
		WHERE corrects_batch_id = ANY($1) AND corrects_batch_id IS NOT NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("read the corrections of lines: %w", err)
	}
	var out []SettledItem
	var id, seller, batchID string
	if _, err := pgx.ForEachRow(rows, []any{&id, &seller, &batchID}, func() error {
		s := explained[batchID]
		out = append(out, SettledItem{AdjustmentID: id, Rule: s.Rule, SubjectID: s.ID, SellerID: seller})
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read the corrections of lines: %w", err)
	}
	return out, nil
}

func withAmounts(ctx context.Context, tx pgx.Tx, stored, named []SettledItem) ([]SettledItem, error) {
	all := stored
	for _, n := range named {
		if !slices.ContainsFunc(stored, func(s SettledItem) bool {
			return s.AdjustmentID == n.AdjustmentID && s.Rule == n.Rule && s.SubjectID == n.SubjectID
		}) {
			all = append(all, n)
		}
	}
	ids := make([]string, len(all))
	for i, s := range all {
		ids[i] = s.AdjustmentID
	}
	rows, err := tx.Query(ctx, `WITH RECURSIVE chain AS (
			SELECT id AS root, id, amount, created_at AS root_at, seller_id FROM wallet_adjustments WHERE id = ANY($1)
			UNION
			SELECT c.root, w.id, w.amount, c.root_at, c.seller_id FROM chain c
			CROSS JOIN LATERAL (SELECT id, amount FROM wallet_adjustments
				WHERE seller_id = c.seller_id AND corrects_batch_id = 'adjustment:' || c.id OFFSET 0) w)
		SELECT root, id, amount FROM chain ORDER BY root_at, root`, ids)
	if err != nil {
		return nil, fmt.Errorf("read the corrections of corrections: %w", err)
	}
	type link struct {
		id     string
		amount int64
	}
	chains := map[string][]link{}
	var roots []string
	var root string
	var l link
	if _, err := pgx.ForEachRow(rows, []any{&root, &l.id, &l.amount}, func() error {
		if chains[root] == nil {
			roots = append(roots, root)
		}
		chains[root] = append(chains[root], l)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read the corrections of corrections: %w", err)
	}
	out := make([]SettledItem, 0, len(all))
	counted := map[ReconciliationSubject]map[string]bool{}
	for _, root := range roots {
		for _, s := range all {
			if s.AdjustmentID != root {
				continue
			}
			item := ReconciliationSubject{s.Rule, s.SubjectID}
			if counted[item] == nil {
				counted[item] = map[string]bool{}
			}
			for _, l := range chains[root] {
				if !counted[item][l.id] {
					counted[item][l.id] = true
					s.Amount += l.amount
				}
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// PayoutAmounts is what the wallet lacks for each of the payouts.
func (b *ReconcileBooks) PayoutAmounts(ctx context.Context, payoutIDs []string) ([]ItemAmount, error) {
	var out []ItemAmount
	err := b.atOneMoment(ctx, func(tx pgx.Tx) error {
		type row struct {
			ID, SellerID string
			Amount       int64
			Status       PayoutStatus
			Unclaimed    bool
		}
		payouts, err := collect[row](ctx, tx, "payouts", `SELECT id, seller_id, amount, status, unclaimed FROM payout_requests
			WHERE id = ANY($1)`, payoutIDs)
		if err != nil {
			return err
		}
		for _, p := range payouts {
			debit, back := books.PayoutBatch(p.ID, p.SellerID, p.Amount), books.PayoutBackBatch(p.ID, p.SellerID, p.Amount)
			stored, err := batchesWhere(ctx, tx, `b.batch_id = ANY($1) AND b.seller_id = $2`, []string{debit.ID, back.ID}, p.SellerID)
			if err != nil {
				return err
			}
			want := sellerLine(debit)
			if p.Status == PayoutStatusRejected && !p.Unclaimed {
				want += sellerLine(back)
			}
			for _, batch := range stored {
				want -= sellerLine(batch)
			}
			out = append(out, ItemAmount{Rule: RulePayoutEntry, SubjectID: p.ID, SellerID: p.SellerID, Amount: want})
		}
		return nil
	})
	return out, err
}

func sellerLine(b books.Batch) int64 {
	var sum int64
	for _, l := range b.Lines {
		if l.Account == books.Seller {
			sum += l.Amount
		}
	}
	return sum
}

// CorrectedOrders returns the ids, after the given one, of the orders with a correction made in [from, to).
func (b *ReconcileBooks) CorrectedOrders(ctx context.Context, from, to time.Time, after string, limit int) ([]string, error) {
	rows, err := b.pool.Query(ctx, `SELECT DISTINCT order_id FROM wallet_adjustments
		WHERE created_at >= $1 AND created_at < $2 AND order_id <> '' AND order_id > $3 ORDER BY order_id LIMIT $4`, from, to, after, limit)
	if err != nil {
		return nil, fmt.Errorf("read corrected orders: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read corrected orders: %w", err)
	}
	return ids, nil
}

var correctionKinds = []books.Kind{books.KindAdjustment, books.KindRepayment, books.KindWriteOff}

// AdjustmentErrors checks the corrections of [from, to) and the named ones against their batches.
func (b *ReconcileBooks) AdjustmentErrors(ctx context.Context, from, to time.Time, ids []string) ([]BookError, error) {
	var out []BookError
	err := b.atOneMoment(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM wallet_adjustments WHERE (created_at >= $1 AND created_at < $2) OR id = ANY($3)
			UNION SELECT reference_id FROM ledger_batches
				WHERE kind = ANY($4) AND ((created_at >= $1 AND created_at < $2) OR reference_id = ANY($3))
			ORDER BY 1`, from, to, ids, correctionKinds)
		if err != nil {
			return fmt.Errorf("read corrections: %w", err)
		}
		all, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return fmt.Errorf("read corrections: %w", err)
		}
		rows, err = tx.Query(ctx, `SELECT `+adjustmentColumns+` FROM wallet_adjustments WHERE id = ANY($1)`, all)
		if err != nil {
			return fmt.Errorf("read corrections: %w", err)
		}
		list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Adjustment, error) {
			var a Adjustment
			return a, scanAdjustment(row, &a)
		})
		if err != nil {
			return fmt.Errorf("read corrections: %w", err)
		}
		batches, err := batchesWhere(ctx, tx, `b.kind = ANY($1) AND b.reference_id = ANY($2)`, correctionKinds, all)
		if err != nil {
			return err
		}
		stored := map[string]Adjustment{}
		for _, a := range list {
			stored[a.ID] = a
		}
		booked := map[string]books.Batch{}
		for _, batch := range batches {
			booked[batch.ReferenceID] = batch
		}
		for _, id := range all {
			a, hasRow := stored[id]
			got, hasBatch := booked[id]
			want := books.CorrectionBatch(KindOfReason(a.Reason), a.ID, a.SellerID, a.OrderID, a.Amount)
			if hasRow && hasBatch && got.ID == want.ID && got.Kind == want.Kind && got.SameContent(want) {
				continue
			}
			out = append(out, BookError{ID: id, Ours: adjustmentText(a, hasRow), Theirs: correctionBatchText(got, hasBatch, a)})
		}
		return nil
	})
	return out, err
}

func adjustmentText(a Adjustment, ok bool) string {
	if !ok {
		return "no row"
	}
	return fmt.Sprintf("%s of %d for order %q", enumtext.Of(a.Reason), a.Amount, a.OrderID)
}

func correctionBatchText(b books.Batch, ok bool, a Adjustment) string {
	if !ok {
		return "no batch"
	}
	whose := ""
	if a.ID != "" && b.SellerID != a.SellerID {
		whose = " of another seller"
	}
	return fmt.Sprintf("batch %s of %s for order %q%s: %v", b.ID, b.Kind, b.OrderID, whose, b.Lines)
}

type sellerStanding struct {
	balance    int64
	debtID     string
	peak       int64
	lastBatch  string
	namedBatch string
}

const sellerStandingSQL = `SELECT who.seller_id,
		(SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account = $2 AND owner_id = who.seller_id),
		COALESCE(d.id, ''), COALESCE(d.peak_amount, 0),
		COALESCE((SELECT b.batch_id FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
			WHERE e.account = $2 AND e.owner_id = who.seller_id ORDER BY b.created_at DESC, b.batch_id DESC LIMIT 1), ''),
		COALESCE((SELECT MIN(batch_id) FROM ledger_batches WHERE seller_id = who.seller_id AND batch_id = ANY($1)), '')
	FROM who LEFT JOIN seller_debts d ON d.seller_id = who.seller_id AND d.closed_at IS NULL
	WHERE who.seller_id <> '' ORDER BY who.seller_id`

func sellerStandings(ctx context.Context, q DBTX, who string, subjects []string, args ...any) ([]sellerStanding, error) {
	rows, err := q.Query(ctx, `WITH who AS (`+who+`) `+sellerStandingSQL, append([]any{subjects, string(books.Seller)}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("read balances and debts: %w", err)
	}
	var out []sellerStanding
	var seller string
	var s sellerStanding
	if _, err := pgx.ForEachRow(rows, []any{&seller, &s.balance, &s.debtID, &s.peak, &s.lastBatch, &s.namedBatch}, func() error {
		out = append(out, s)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read balances and debts: %w", err)
	}
	return out, nil
}

func (s sellerStanding) batch() string {
	if s.namedBatch != "" {
		return s.namedBatch
	}
	return s.lastBatch
}

func balanceText(balance int64) string { return "balance of " + strconv.FormatInt(balance, 10) }

// DebtErrors checks that the sellers with a batch in [from, to), with an open debt or of the named subjects have the
// debt that their balance asks for.
func (b *ReconcileBooks) DebtErrors(ctx context.Context, from, to time.Time, subjects []string) ([]BookError, error) {
	states, err := sellerStandings(ctx, b.pool, `SELECT seller_id FROM ledger_batches WHERE created_at >= $3 AND created_at < $4
		UNION SELECT seller_id FROM seller_debts WHERE closed_at IS NULL OR id = ANY($1)
		UNION SELECT seller_id FROM ledger_batches WHERE batch_id = ANY($1)`, subjects, from, to)
	if err != nil {
		return nil, err
	}
	var out []BookError
	for _, s := range states {
		debt := "no open debt"
		if s.debtID != "" {
			debt = "open debt with a peak of " + strconv.FormatInt(s.peak, 10)
		}
		if fits := s.balance >= 0 && s.debtID == "" || s.balance < 0 && s.debtID != "" && s.peak >= -s.balance; fits {
			continue
		}
		id := s.debtID
		if id == "" {
			id = s.batch()
		}
		out = append(out, BookError{ID: id, Ours: balanceText(s.balance), Theirs: debt})
	}
	return out, nil
}

// ErasedWalletErrors returns the erased accounts with money, of those erased or booked in [from, to) and of the named batches.
func (b *ReconcileBooks) ErasedWalletErrors(ctx context.Context, from, to time.Time, subjects []string) ([]BookError, error) {
	states, err := sellerStandings(ctx, b.pool, `SELECT user_id AS seller_id FROM erased_accounts WHERE erased_at >= $3 AND erased_at < $4
			OR user_id IN (SELECT seller_id FROM ledger_batches WHERE created_at >= $3 AND created_at < $4)
		UNION SELECT x.user_id FROM erased_accounts x JOIN ledger_batches b ON b.seller_id = x.user_id WHERE b.batch_id = ANY($1)`,
		subjects, from, to)
	if err != nil {
		return nil, err
	}
	var out []BookError
	for _, s := range states {
		if s.balance > 0 {
			out = append(out, BookError{ID: s.batch(), Ours: balanceText(s.balance), Theirs: "0, the account is erased"})
		}
	}
	return out, nil
}
