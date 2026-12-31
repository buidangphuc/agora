package store_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

var voucherCommission = withBreakdown(300000, 10000, 500)

type sqlTape struct {
	mu     sync.Mutex
	failAt int
	before func(label string)
	lines  []string
}

func (s *sqlTape) reset(failAt int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failAt, s.lines = failAt, nil
}

func (s *sqlTape) read() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.lines)
}

func (s *sqlTape) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	label := sqlLabel(q.SQL, q.Args)
	s.mu.Lock()
	s.lines = append(s.lines, label)
	fail := len(s.lines) == s.failAt
	s.mu.Unlock()
	if s.before != nil {
		s.before(label)
	}
	if !fail {
		return ctx
	}
	failed, cancel := context.WithCancelCause(ctx)
	cancel(errors.New("boom"))
	return failed
}

func (s *sqlTape) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func sqlLabel(sql string, args []any) string {
	flat := strings.Join(strings.Fields(sql), " ")
	has := func(parts ...string) bool {
		for _, p := range parts {
			if !strings.Contains(flat, p) {
				return false
			}
		}
		return true
	}
	switch {
	case has("FROM payment_transactions WHERE", "FOR UPDATE"):
		return "lock payment"
	case has("pg_advisory_xact_lock"):
		return fmt.Sprintf("lock seller %v", args[0])
	case has("INSERT INTO payment_refunds"):
		return fmt.Sprintf("insert refund %v", args[0])
	case has("FROM payment_refunds WHERE id ="):
		return fmt.Sprintf("read refund %v", args[0])
	case has("FROM payment_refunds WHERE payment_id =", "AND undo_all_goods"):
		return "read undone goods"
	case has("FROM payment_refunds WHERE payment_id ="):
		return "list refunds"
	case has("UPDATE payment_transactions"):
		return fmt.Sprintf("update payment %v", args[1])
	case has("INSERT INTO wallet_ledger"):
		return fmt.Sprintf("insert %v %v", args[2], args[3])
	case has("SUM(d.amount)", "COMMISSION_REVERSAL"):
		return "sum COMMISSION_REVERSAL"
	case has("SUM(d.amount)", "PLATFORM_VOUCHER_CLAWBACK"):
		return "sum PLATFORM_VOUCHER_CLAWBACK"
	case has("FROM wallet_ledger WHERE type ="):
		return fmt.Sprintf("read %v", args[0])
	}
	return flat
}

func tapedLedger(t *testing.T, pool *pgxpool.Pool) (*store.PostgresSettlementLedger, *sqlTape) {
	t.Helper()
	tape := &sqlTape{}
	cfg := pool.Config()
	cfg.ConnConfig.Tracer = tape
	taped, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(taped.Close)
	return store.NewPostgresSettlementLedger(taped), tape
}

func moneyState(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT concat_ws(' ', 'payment', order_id, amount, refunded_amount, status, provider_reference) FROM payment_transactions`,
		`SELECT concat_ws(' ', 'refund', p.order_id, r.id, r.source, r.source_id, r.requested_amount, r.amount, r.reason)
			FROM payment_refunds r JOIN payment_transactions p ON p.id = r.payment_id`,
		`SELECT concat_ws(' ', 'ledger', w.seller_id, w.type, w.amount, w.status, COALESCE(p.order_id, w.reference_id), w.commission_rate_bps)
			FROM wallet_ledger w LEFT JOIN payment_transactions p ON p.id = w.reference_id`,
	} {
		rows, err := pool.Query(context.Background(), q)
		if err != nil {
			t.Fatalf("read state: %v", err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("read state: %v", err)
		}
		slices.Sort(lines)
		out = append(out, lines...)
	}
	return out
}

func wantLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("%s:\n got:\n  %s\nwant:\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

type settlementCase struct {
	credit bool
	name   string
	setup  func(t *testing.T, s stores)
	run    func(ctx context.Context, l *store.PostgresSettlementLedger, paymentID string) (string, error)
	before func(t *testing.T, pool *pgxpool.Pool) func(label string)
	steps  []string
	result string
	err    error
	state  []string
}

func (c settlementCase) stepError(step string) string {
	flow := map[string]string{
		"begin": "begin refund tx: ", "lock payment": "lock payment tx: ", "commit": "commit refund: ",
	}
	if c.credit {
		flow = map[string]string{
			"begin": "begin credit tx: ", "lock payment": "lock settled payment tx: ", "commit": "commit credit: ",
		}
	}
	if want, ok := flow[step]; ok {
		return want
	}
	switch {
	case step == "sum COMMISSION_REVERSAL":
		return "sum commission reversals: "
	case step == "sum PLATFORM_VOUCHER_CLAWBACK":
		return "sum platform voucher clawbacks: "
	case step == "list refunds":
		return "list refunds: "
	case strings.HasPrefix(step, "lock seller "):
		return "lock seller ledger: "
	case strings.HasPrefix(step, "update payment "):
		return "refund payment tx: "
	case step == "read undone goods":
		return "read undone goods: "
	case strings.HasPrefix(step, "read refund "):
		return "load refund: "
	case strings.HasPrefix(step, "insert refund "):
		return "insert refund: "
	case strings.HasPrefix(step, "read "):
		return "load ledger entry by reference: "
	}
	return "insert ledger entry once: "
}

func refundCall(req store.RefundRequest) func(context.Context, *store.PostgresSettlementLedger, string) (string, error) {
	return func(ctx context.Context, l *store.PostgresSettlementLedger, paymentID string) (string, error) {
		req.PaymentID = paymentID
		res, err := l.ApplyRefund(ctx, req)
		if err != nil && !reflect.DeepEqual(res, store.RefundResult{}) {
			return "", fmt.Errorf("result %+v next to error %w", res, err)
		}
		return fmt.Sprintf("payment %d/%d status %d ref %s, refund %q %d of %d, created %t, deducted %t",
			res.Transaction.RefundedAmount, res.Transaction.Amount, res.Transaction.Status, res.Transaction.ProviderReference,
			res.Refund.ID, res.Refund.Amount, res.Refund.RequestedAmount, res.Created, res.Deducted), err
	}
}

func strictRefund(id string, amount int64, before ...int64) store.RefundRequest {
	undone := amount
	for _, b := range before {
		undone += b
	}
	req := storetest.Request(id, amount)
	req.Reason, req.Undo = "x", storetest.Sums(320000, undone, 10000)
	return req
}

func clampRefund(id string, amount int64) store.RefundRequest {
	return store.RefundRequest{
		Key: "return:" + id, Source: store.RefundSourceReturn, SourceID: id,
		Requested: amount, Reason: "x", Mode: store.RefundClamp,
	}
}

func remainderRefund(id string) store.RefundRequest {
	return store.RefundRequest{
		Key: "cancel:" + id, Source: store.RefundSourceOrderCancel, SourceID: id,
		Reason: "x", Mode: store.RefundRemainder,
	}
}

func creditCall(seller string, c store.Commissionable) func(context.Context, *store.PostgresSettlementLedger, string) (string, error) {
	return func(ctx context.Context, l *store.PostgresSettlementLedger, _ string) (string, error) {
		res, err := l.CreditSettlement(ctx, "o", seller, c)
		if err != nil && !reflect.DeepEqual(res, store.CreditResult{}) {
			return "", fmt.Errorf("result %+v next to error %w", res, err)
		}
		return fmt.Sprintf("payment %d/%d status %d, credit %s %s %d, credited %t, deducted %t",
			res.Transaction.RefundedAmount, res.Transaction.Amount, res.Transaction.Status,
			res.Credit.SellerID, res.Credit.Type, res.Credit.Amount, res.Credited, res.Deducted), err
	}
}

func setupSteps(t *testing.T, s stores, credit *store.Commissionable, refunds ...store.RefundRequest) {
	t.Helper()
	ctx := context.Background()
	tx := paidTx(t, s, "o", 320000)
	if credit != nil {
		if _, err := s.settle.CreditSettlement(ctx, "o", "seller", *credit); err != nil {
			t.Fatalf("credit: %v", err)
		}
	}
	for _, r := range refunds {
		r.PaymentID = tx.ID
		if _, err := s.settle.ApplyRefund(ctx, r); err != nil {
			t.Fatalf("refund %s: %v", r.Key, err)
		}
	}
}

func prepared(credit *store.Commissionable, refunds ...store.RefundRequest) func(*testing.T, stores) {
	return func(t *testing.T, s stores) { setupSteps(t, s, credit, refunds...) }
}

func takeKeyForAnotherPayment(t *testing.T, pool *pgxpool.Pool) func(string) {
	return func(label string) {
		if label == "insert refund rpc:r1" {
			mustExec(t, pool, `INSERT INTO payment_refunds (id, payment_id, source, source_id, requested_amount, amount, reason)
				SELECT 'rpc:r1', id, 'SELLER_OR_ADMIN', 'r1', 500, 500, 'x' FROM payment_transactions WHERE order_id = 'o2'`)
		}
	}
}

func runSettlementCase(t *testing.T, c settlementCase) {
	ctx := context.Background()
	s, pool := commissionPostgres(t)
	c.setup(t, s)
	payment, err := s.settle.SettledTransaction(ctx, "o")
	if err != nil && !errors.Is(err, store.ErrNotSettled) {
		t.Fatalf("load payment: %v", err)
	}
	ledger, tape := tapedLedger(t, pool)
	initial := moneyState(t, pool)

	for i, step := range c.steps {
		if step == "rollback" || c.before != nil {
			continue
		}
		tape.reset(i + 1)
		_, err := c.run(ctx, ledger, payment.ID)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("failure at step %d %q: want the injected error, got %v", i+1, step, err)
		}
		if got, _, _ := strings.Cut(err.Error(), "timeout: context already done"); got != c.stepError(step) {
			t.Fatalf("failure at step %d %q: error starts with %q, want %q", i+1, step, got, c.stepError(step))
		}
		got := tape.read()
		if len(got) > i+1 && got[i+1] == "rollback" {
			got = got[:i+1]
		}
		wantLines(t, fmt.Sprintf("statements up to the failure at step %d", i+1), got, c.steps[:i+1])
		wantLines(t, fmt.Sprintf("state after a failure at step %d %q", i+1, step), moneyState(t, pool), initial)
	}

	if c.before != nil {
		tape.before = c.before(t, pool)
	}
	tape.reset(0)
	result, err := c.run(ctx, ledger, payment.ID)
	if !errors.Is(err, c.err) {
		t.Fatalf("want error %v, got %v", c.err, err)
	}
	wantLines(t, "statements", tape.read(), c.steps)
	if err == nil && result != c.result {
		t.Fatalf("result:\n got %s\nwant %s", result, c.result)
	}
	want := c.state
	if want == nil {
		want = initial
	}
	wantLines(t, "state", moneyState(t, pool), want)
}

func TestApplyRefund_StepsAndFailures(t *testing.T) {
	for _, c := range []settlementCase{
		{
			name:  "full refund",
			setup: prepared(&voucherCommission),
			run:   refundCall(strictRefund("r1", 320000)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"insert refund rpc:r1",
				"update payment 320000",
				"read ORDER_SETTLEMENT",
				"lock seller seller",
				"insert REFUND_DEDUCTION -320000",
				"read COMMISSION",
				"read undone goods",
				"sum COMMISSION_REVERSAL",
				"insert COMMISSION_REVERSAL 15000",
				"sum PLATFORM_VOUCHER_CLAWBACK",
				"insert PLATFORM_VOUCHER_CLAWBACK -10000",
				"commit",
			},
			result: `payment 320000/320000 status 4 ref REFUND:x, refund "rpc:r1" 320000 of 320000, created true, deducted true`,
			state: []string{
				"payment o 320000 320000 4 REFUND:x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 320000 320000 x",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller COMMISSION_REVERSAL 15000 COMPLETED rpc:r1",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -10000 COMPLETED rpc:r1",
				"ledger seller REFUND_DEDUCTION -320000 COMPLETED rpc:r1",
			},
		},
		{
			name:  "partial refund",
			setup: prepared(&voucherCommission),
			run:   refundCall(strictRefund("r1", 128000)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"insert refund rpc:r1",
				"update payment 128000",
				"read ORDER_SETTLEMENT",
				"lock seller seller",
				"insert REFUND_DEDUCTION -128000",
				"read COMMISSION",
				"read undone goods",
				"sum COMMISSION_REVERSAL",
				"insert COMMISSION_REVERSAL 6000",
				"sum PLATFORM_VOUCHER_CLAWBACK",
				"insert PLATFORM_VOUCHER_CLAWBACK -4000",
				"commit",
			},
			result: `payment 128000/320000 status 5 ref REFUND:x, refund "rpc:r1" 128000 of 128000, created true, deducted true`,
			state: []string{
				"payment o 320000 128000 5 REFUND:x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 128000 128000 x",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller COMMISSION_REVERSAL 6000 COMPLETED rpc:r1",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -4000 COMPLETED rpc:r1",
				"ledger seller REFUND_DEDUCTION -128000 COMPLETED rpc:r1",
			},
		},
		{
			name:  "remainder after a partial refund",
			setup: prepared(&voucherCommission, strictRefund("r1", 128000)),
			run:   refundCall(remainderRefund("o")),
			steps: []string{
				"begin",
				"lock payment",
				"read refund cancel:o",
				"insert refund cancel:o",
				"update payment 320000",
				"read ORDER_SETTLEMENT",
				"lock seller seller",
				"insert REFUND_DEDUCTION -192000",
				"read COMMISSION",
				"read undone goods",
				"sum COMMISSION_REVERSAL",
				"insert COMMISSION_REVERSAL 9000",
				"sum PLATFORM_VOUCHER_CLAWBACK",
				"insert PLATFORM_VOUCHER_CLAWBACK -6000",
				"commit",
			},
			result: `payment 320000/320000 status 4 ref REFUND:x, refund "cancel:o" 192000 of 192000, created true, deducted true`,
			state: []string{
				"payment o 320000 320000 4 REFUND:x",
				"refund o cancel:o ORDER_CANCEL o 192000 192000 x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 128000 128000 x",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller COMMISSION_REVERSAL 6000 COMPLETED rpc:r1",
				"ledger seller COMMISSION_REVERSAL 9000 COMPLETED cancel:o",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -4000 COMPLETED rpc:r1",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -6000 COMPLETED cancel:o",
				"ledger seller REFUND_DEDUCTION -128000 COMPLETED rpc:r1",
				"ledger seller REFUND_DEDUCTION -192000 COMPLETED cancel:o",
			},
		},
		{
			name:  "refund before the credit",
			setup: prepared(nil),
			run:   refundCall(strictRefund("r1", 128000)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"insert refund rpc:r1",
				"update payment 128000",
				"read ORDER_SETTLEMENT",
				"commit",
			},
			result: `payment 128000/320000 status 5 ref REFUND:x, refund "rpc:r1" 128000 of 128000, created true, deducted false`,
			state: []string{
				"payment o 320000 128000 5 REFUND:x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 128000 128000 x",
			},
		},
		{
			name:  "applied zero",
			setup: prepared(&voucherCommission, strictRefund("r1", 320000)),
			run:   refundCall(clampRefund("r2", 5)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund return:r2",
				"insert refund return:r2",
				"commit",
			},
			result: `payment 320000/320000 status 4 ref REFUND:x, refund "return:r2" 0 of 5, created true, deducted false`,
			state: []string{
				"payment o 320000 320000 4 REFUND:x",
				"refund o return:r2 RETURN r2 5 0 x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 320000 320000 x",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller COMMISSION_REVERSAL 15000 COMPLETED rpc:r1",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -10000 COMPLETED rpc:r1",
				"ledger seller REFUND_DEDUCTION -320000 COMPLETED rpc:r1",
			},
		},
		{
			name:  "replay",
			setup: prepared(&voucherCommission, strictRefund("r1", 128000)),
			run:   refundCall(strictRefund("r1", 128000)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"rollback",
			},
			result: `payment 128000/320000 status 5 ref REFUND:x, refund "rpc:r1" 128000 of 128000, created false, deducted false`,
		},
		{
			name:  "key reused with another amount",
			setup: prepared(&voucherCommission, strictRefund("r1", 128000)),
			run:   refundCall(strictRefund("r1", 1)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"rollback",
			},
			err: store.ErrRefundIDConflict,
		},
		{
			name:  "nothing remains",
			setup: prepared(&voucherCommission, strictRefund("r1", 320000)),
			run:   refundCall(remainderRefund("o")),
			steps: []string{
				"begin",
				"lock payment",
				"read refund cancel:o",
				"rollback",
			},
			result: `payment 320000/320000 status 4 ref REFUND:x, refund "" 0 of 0, created false, deducted false`,
		},
		{
			name:  "credit without commission or voucher",
			setup: prepared(&store.Commissionable{}),
			run:   refundCall(strictRefund("r1", 128000)),
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"insert refund rpc:r1",
				"update payment 128000",
				"read ORDER_SETTLEMENT",
				"lock seller seller",
				"insert REFUND_DEDUCTION -128000",
				"read COMMISSION",
				"read undone goods",
				"commit",
			},
			result: `payment 128000/320000 status 5 ref REFUND:x, refund "rpc:r1" 128000 of 128000, created true, deducted true`,
			state: []string{
				"payment o 320000 128000 5 REFUND:x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 128000 128000 x",
				"ledger seller ORDER_SETTLEMENT 320000 COMPLETED o",
				"ledger seller REFUND_DEDUCTION -128000 COMPLETED rpc:r1",
			},
		},
		{
			name: "key taken by another payment during the call",
			setup: func(t *testing.T, s stores) {
				prepared(&voucherCommission)(t, s)
				paidTx(t, s, "o2", 500)
			},
			run:    refundCall(strictRefund("r1", 128000)),
			before: takeKeyForAnotherPayment,
			steps: []string{
				"begin",
				"lock payment",
				"read refund rpc:r1",
				"insert refund rpc:r1",
				"read refund rpc:r1",
				"rollback",
			},
			err: store.ErrRefundIDConflict,
			state: []string{
				"payment o 320000 0 2 MOCK-REF",
				"payment o2 500 0 2 MOCK-REF",
				"refund o2 rpc:r1 SELLER_OR_ADMIN r1 500 500 x",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) { runSettlementCase(t, c) })
	}
}

func TestApplyRefund_FailedReadOfATakenKeyWritesNothing(t *testing.T) {
	ctx := context.Background()
	s, pool := commissionPostgres(t)
	prepared(&voucherCommission)(t, s)
	paidTx(t, s, "o2", 500)
	payment, err := s.settle.SettledTransaction(ctx, "o")
	if err != nil {
		t.Fatalf("load payment: %v", err)
	}
	ledger, tape := tapedLedger(t, pool)
	tape.before = takeKeyForAnotherPayment(t, pool)
	tape.reset(5)
	_, err = refundCall(strictRefund("r1", 128000))(ctx, ledger, payment.ID)
	if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), "load refund: ") {
		t.Fatalf("want the injected error of the second read, got %v", err)
	}
	wantRefunds(t, s, payment.ID, 0, store.PaymentStatusPaid, 0)
}

func TestCreditSettlement_StepsAndFailures(t *testing.T) {
	for _, c := range []settlementCase{
		{
			name:   "first credit",
			credit: true,
			setup:  prepared(nil),
			run:    creditCall("seller", voucherCommission),
			steps: []string{
				"begin",
				"lock payment",
				"lock seller seller",
				"insert ORDER_SETTLEMENT 330000",
				"insert COMMISSION -15000",
				"read COMMISSION",
				"list refunds",
				"commit",
			},
			result: `payment 0/320000 status 2, credit seller ORDER_SETTLEMENT 330000, credited true, deducted false`,
			state: []string{
				"payment o 320000 0 2 MOCK-REF",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
			},
		},
		{
			name:   "refunds before the credit",
			credit: true,
			setup:  prepared(nil, strictRefund("r1", 128000), strictRefund("r2", 192000, 128000), clampRefund("r3", 5)),
			run:    creditCall("seller", voucherCommission),
			steps: []string{
				"begin",
				"lock payment",
				"lock seller seller",
				"insert ORDER_SETTLEMENT 330000",
				"insert COMMISSION -15000",
				"read COMMISSION",
				"list refunds",
				"insert REFUND_DEDUCTION -128000",
				"insert COMMISSION_REVERSAL 6000",
				"insert PLATFORM_VOUCHER_CLAWBACK -4000",
				"insert REFUND_DEDUCTION -192000",
				"insert COMMISSION_REVERSAL 9000",
				"insert PLATFORM_VOUCHER_CLAWBACK -6000",
				"commit",
			},
			result: `payment 320000/320000 status 4, credit seller ORDER_SETTLEMENT 330000, credited true, deducted true`,
			state: []string{
				"payment o 320000 320000 4 REFUND:x",
				"refund o return:r3 RETURN r3 5 0 x",
				"refund o rpc:r1 SELLER_OR_ADMIN r1 128000 128000 x",
				"refund o rpc:r2 SELLER_OR_ADMIN r2 192000 192000 x",
				"ledger seller COMMISSION -15000 COMPLETED o 500",
				"ledger seller COMMISSION_REVERSAL 6000 COMPLETED rpc:r1",
				"ledger seller COMMISSION_REVERSAL 9000 COMPLETED rpc:r2",
				"ledger seller ORDER_SETTLEMENT 330000 COMPLETED o",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -4000 COMPLETED rpc:r1",
				"ledger seller PLATFORM_VOUCHER_CLAWBACK -6000 COMPLETED rpc:r2",
				"ledger seller REFUND_DEDUCTION -128000 COMPLETED rpc:r1",
				"ledger seller REFUND_DEDUCTION -192000 COMPLETED rpc:r2",
			},
		},
		{
			name:   "replay",
			credit: true,
			setup:  prepared(&voucherCommission, strictRefund("r1", 128000)),
			run:    creditCall("seller", voucherCommission),
			steps: []string{
				"begin",
				"lock payment",
				"lock seller seller",
				"insert ORDER_SETTLEMENT 330000",
				"read ORDER_SETTLEMENT",
				"read COMMISSION",
				"list refunds",
				"insert REFUND_DEDUCTION -128000",
				"read REFUND_DEDUCTION",
				"insert COMMISSION_REVERSAL 6000",
				"read COMMISSION_REVERSAL",
				"insert PLATFORM_VOUCHER_CLAWBACK -4000",
				"read PLATFORM_VOUCHER_CLAWBACK",
				"commit",
			},
			result: `payment 128000/320000 status 5, credit seller ORDER_SETTLEMENT 330000, credited false, deducted false`,
		},
		{
			name:   "replay for another seller",
			credit: true,
			setup:  prepared(&voucherCommission, strictRefund("r1", 128000)),
			run:    creditCall("other", voucherCommission),
			steps: []string{
				"begin",
				"lock payment",
				"lock seller other",
				"insert ORDER_SETTLEMENT 330000",
				"read ORDER_SETTLEMENT",
				"read COMMISSION",
				"list refunds",
				"lock seller seller",
				"insert REFUND_DEDUCTION -128000",
				"read REFUND_DEDUCTION",
				"insert COMMISSION_REVERSAL 6000",
				"read COMMISSION_REVERSAL",
				"insert PLATFORM_VOUCHER_CLAWBACK -4000",
				"read PLATFORM_VOUCHER_CLAWBACK",
				"commit",
			},
			result: `payment 128000/320000 status 5, credit seller ORDER_SETTLEMENT 330000, credited false, deducted false`,
		},
		{
			name:   "no settled payment",
			credit: true,
			setup:  func(*testing.T, stores) {},
			run:    creditCall("seller", voucherCommission),
			steps: []string{
				"begin",
				"lock payment",
				"rollback",
			},
			err: store.ErrNotSettled,
		},
	} {
		t.Run(c.name, func(t *testing.T) { runSettlementCase(t, c) })
	}
}
