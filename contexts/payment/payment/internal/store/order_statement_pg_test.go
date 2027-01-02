package store_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func eachStatementBackend(t *testing.T, fn func(t *testing.T, s stores)) {
	t.Run("memory", func(t *testing.T) { fn(t, inMemoryStores(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, commissionStores(migratedPool(t))) })
}

func readStatementOf(t *testing.T, s stores, order string, reader store.StatementReader) store.OrderStatement {
	t.Helper()
	out, err := s.settle.OrderStatement(context.Background(), order, reader)
	if err != nil {
		t.Fatalf("statement of %s for %+v: %v", order, reader, err)
	}
	return out
}

func sellerReader(id string) store.StatementReader { return store.StatementReader{UserID: id} }

func timeless(s store.OrderStatement) store.OrderStatement {
	s.ReleasedAt = nil
	s.Entries = slices.Clone(s.Entries)
	for i := range s.Entries {
		s.Entries[i].CreatedAt = time.Time{}
	}
	return s
}

func byLineID(es []store.LedgerEntry) []store.LedgerEntry {
	out := slices.Clone(es)
	slices.SortFunc(out, func(a, b store.LedgerEntry) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func wantTheLinesOfTheWallet(t *testing.T, s stores, st store.OrderStatement) {
	t.Helper()
	all, _, err := s.ledger.ListEntries(context.Background(), st.SellerID, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var wallet []store.LedgerEntry
	var sum, totals int64
	for _, e := range all {
		if e.OrderID == st.OrderID {
			wallet = append(wallet, e)
			sum += e.Amount
		}
	}
	for _, x := range st.Totals {
		totals += x.Amount
	}
	if got, want := byLineID(st.Entries), byLineID(wallet); !slices.EqualFunc(got, want, func(a, b store.LedgerEntry) bool {
		at := a.CreatedAt.Equal(b.CreatedAt)
		a.CreatedAt, b.CreatedAt = time.Time{}, time.Time{}
		return at && a == b
	}) {
		t.Fatalf("order %s: statement %+v, wallet %+v", st.OrderID, got, want)
	}
	if st.Net != sum || totals != sum {
		t.Fatalf("order %s: net %d totals %d, wallet %d", st.OrderID, st.Net, totals, sum)
	}
}

func TestTheStatementAgreesWithTheWallet(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	pg, memory := commissionStores(pool), inMemoryStores(t)
	both := []stores{memory, pg}
	must := func(seed uint64, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
	for seed := range uint64(100) {
		order, seller := fmt.Sprintf("o-%d", seed), fmt.Sprintf("s-%d", seed)
		series := randomSeries(seed, order, seller)
		for _, s := range both {
			if !series.cash {
				tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{
					OrderID: order, BuyerID: "buyer", Amount: series.value - series.xu, XuAmount: series.xu,
				})
				must(seed, err)
				tx, err = s.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK")
				must(seed, err)
				if tx.Amount > 0 {
					must(seed, s.receive(tx))
				}
				_, err = s.settle.CreditSettlement(ctx, order, seller, withBreakdown(series.items, series.platform, 500))
				must(seed, err)
			} else {
				must(seed, s.settle.CreditCodShare(ctx, store.CodSale{
					OrderID: order, SellerID: seller, Cash: series.value - series.xu, Xu: series.xu, Voucher: series.platform,
				}))
			}
			for _, i := range series.booking {
				in := series.undos[i]
				_, err := s.settle.BookUndo(ctx, in)
				must(seed, err)
				if state := cashStateOf(series, i); state != orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED {
					must(seed, s.settle.MoveUndoCash(ctx, in.Undo.ID, state))
				}
			}
			if seed%4 == 0 {
				must(seed, s.book(books.CorrectionBatch(books.KindAdjustment, "fix-"+order, seller, order, -1000)))
			}
		}
		fromPG := readStatementOf(t, pg, order, sellerReader(seller))
		fromMemory := readStatementOf(t, memory, order, sellerReader(seller))
		wantTheLinesOfTheWallet(t, pg, fromPG)
		wantTheLinesOfTheWallet(t, memory, fromMemory)
		var owned int64
		must(seed, pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM ledger_entries
			WHERE account = 'seller' AND order_id = $1 AND owner_id = $2`, order, seller).Scan(&owned))
		if fromPG.Net != owned {
			t.Fatalf("seed %d: net %d, entries of the seller %d", seed, fromPG.Net, owned)
		}
		if !reflect.DeepEqual(timeless(fromPG), timeless(fromMemory)) {
			t.Fatalf("seed %d: postgres %+v cash %+v, memory %+v cash %+v", seed, fromPG, fromPG.Cash, fromMemory, fromMemory.Cash)
		}
	}
}

func TestTheStatementOfEachSellerAgreesWithHisWallet(t *testing.T) {
	eachStatementBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		settle(t, s, "o", "a", 500000, withBreakdown(500000, 0, 500))
		if err := s.settle.ReleaseOrder(ctx, "o", "b", time.Now()); err != nil {
			t.Fatal(err)
		}
		staff := store.StatementReader{UserID: "staff", Staff: true}
		check := func(netA, netB int64) {
			t.Helper()
			a, b := readStatementOf(t, s, "o", sellerReader("a")), readStatementOf(t, s, "o", sellerReader("b"))
			wantTheLinesOfTheWallet(t, s, a)
			wantTheLinesOfTheWallet(t, s, b)
			seen := readStatementOf(t, s, "o", staff)
			if a.Net != netA || b.Net != netB || seen.SellerID != "b" || seen.Net != netB || !slices.Equal(seen.OtherSellerIDs, []string{"a"}) ||
				len(a.OtherSellerIDs) != 0 || len(b.OtherSellerIDs) != 0 {
				t.Fatalf("a %+v, b %+v, staff %+v", a, b, seen)
			}
		}
		if got := readStatementOf(t, s, "o", sellerReader("a")); got.Net != 475000 || got.CommissionRateBps != 500 {
			t.Fatalf("a %+v", got)
		}
		if got := readStatementOf(t, s, "o", sellerReader("b")); len(got.Entries) != 0 || got.Net != 0 {
			t.Fatalf("b %+v", got)
		}
		for _, fix := range []books.Batch{
			books.CorrectionBatch(books.KindAdjustment, "to-b", "b", "o", 475000),
			books.CorrectionBatch(books.KindAdjustment, "from-a", "a", "o", -475000),
		} {
			if err := s.book(fix); err != nil {
				t.Fatal(err)
			}
		}
		check(0, 475000)
		if got := readStatementOf(t, s, "o", sellerReader("b")); got.CommissionRateBps != 0 || len(got.Entries) != 1 {
			t.Fatalf("b %+v", got)
		}
	})
}

func TestAStatementSumsTheUndosOfItsOwnOrder(t *testing.T) {
	eachStatementBackend(t, func(t *testing.T, s stores) {
		sale := func(order, seller string, money, voucher, commission int64, rate int32) {
			t.Helper()
			b, ok := books.Sale{OrderID: order, SellerID: seller, Money: money, Voucher: voucher, Commission: commission, RateBps: rate}.Batch()
			if !ok {
				t.Fatal("nothing to write")
			}
			book(t, s, b)
		}
		undo := func(id, order, seller string, goods, undone, paid, voucher, commission int64) {
			t.Helper()
			book(t, s, batchOf(t)(books.Undo{
				ID: "rpc:" + id, OrderID: order, SellerID: seller, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
				Goods: goods, Money: goods, Voucher: voucher, GoodsPaid: paid, GoodsUndone: undone,
			}.Batch(commission)))
		}
		sale("o1", "seller-1", 320000, 10000, 15000, 500)
		sale("o2", "seller-2", 100000, 5000, 2400, 300)
		sale("o3", "seller-1", 70000, 0, 0, 0)
		undo("r1", "o1", "seller-1", 64000, 64000, 320000, 2000, 15000)
		undo("r2", "o1", "seller-1", 64000, 128000, 320000, 2000, 15000)
		undo("r3", "o2", "seller-2", 50000, 50000, 100000, 2500, 2400)
		for _, want := range []struct {
			order, seller string
			totals        map[paymentv1.WalletTransactionType]int64
			net           int64
			bps           int32
		}{
			{"o1", "seller-1", map[paymentv1.WalletTransactionType]int64{
				typeSale: 330000, typeCommission: -15000, typeCommissionBack: 6000, typeRefund: -128000, typeVoucherClawback: -4000,
			}, 189000, 500},
			{"o2", "seller-2", map[paymentv1.WalletTransactionType]int64{
				typeSale: 105000, typeCommission: -2400, typeCommissionBack: 1200, typeRefund: -50000, typeVoucherClawback: -2500,
			}, 51300, 300},
			{"o3", "seller-1", map[paymentv1.WalletTransactionType]int64{typeSale: 70000}, 70000, 0},
		} {
			got := readStatementOf(t, s, want.order, sellerReader(want.seller))
			totals := map[paymentv1.WalletTransactionType]int64{}
			for _, total := range got.Totals {
				totals[total.Type] = total.Amount
			}
			if len(totals) != len(got.Totals) || !maps.Equal(totals, want.totals) || got.Net != want.net || got.CommissionRateBps != want.bps {
				t.Errorf("%s reads %+v", want.order, got)
			}
		}
	})
}

func cashReturn(order, seller, id string, seq int32, before, goods, value int64) store.UndoAsked {
	return store.UndoAsked{Undo: store.Undo{Undo: books.Undo{
		ID: "return:" + id, OrderID: order, SellerID: seller, Kind: orderv1.UndoKind_UNDO_KIND_RETURN,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER,
		Before: before, OrderValue: value, Goods: goods, Money: goods, GoodsPaid: value, GoodsUndone: before + goods,
	}, ReturnID: id, Seq: seq, Asked: goods}}
}

func bookCash(t *testing.T, s stores, in store.UndoAsked, state orderv1.UndoMoneyState) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.settle.BookUndo(ctx, in); err != nil {
		t.Fatal(err)
	}
	if state != orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED {
		if err := s.settle.MoveUndoCash(ctx, in.Undo.ID, state); err != nil {
			t.Fatal(err)
		}
	}
}

func completeCash(t *testing.T, s stores, order, seller string, cash int64) {
	t.Helper()
	if err := s.settle.CreditCodShare(context.Background(), store.CodSale{OrderID: order, SellerID: seller, Cash: cash}); err != nil {
		t.Fatal(err)
	}
}

func wantCash(t *testing.T, st store.OrderStatement, received, givenBack int64) {
	t.Helper()
	if st.Cash == nil || *st.Cash != (store.StatementCash{Received: received, GivenBack: givenBack}) || len(st.Entries) != 0 || st.Net != 0 {
		t.Fatalf("statement %+v cash %+v, want %d received and %d given back", st, st.Cash, received, givenBack)
	}
}

func TestTheCashOfAnOrderStandsBesideItsLines(t *testing.T) {
	eachStatementBackend(t, func(t *testing.T, s stores) {
		completeCash(t, s, "o", "s", 300000)
		in := cashReturn("o", "s", "r1", 1, 0, 100000, 300000)
		bookCash(t, s, in, orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED)
		wantCash(t, readStatementOf(t, s, "o", sellerReader("s")), 300000, 0)
		if err := s.settle.MoveUndoCash(context.Background(), in.Undo.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE); err != nil {
			t.Fatal(err)
		}
		wantCash(t, readStatementOf(t, s, "o", sellerReader("s")), 300000, 100000)
	})
}

func TestOnlyCashThatIsDoneWasGivenBack(t *testing.T) {
	eachStatementBackend(t, func(t *testing.T, s stores) {
		completeCash(t, s, "o", "s", 300000)
		bookCash(t, s, cashReturn("o", "s", "r1", 1, 0, 50000, 300000), orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED)
		bookCash(t, s, cashReturn("o", "s", "r2", 2, 50000, 50000, 300000), orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED)
		refused := cashReturn("o", "s", "r3", 3, 100000, 50000, 300000)
		refused.Invalid = true
		bookCash(t, s, refused, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)
		wantCash(t, readStatementOf(t, s, "o", sellerReader("s")), 300000, 0)
	})
}

func TestTheStatementSaysWhenTheOrderWasReleased(t *testing.T) {
	eachStatementBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		first := time.Now().UTC().Truncate(time.Microsecond)
		release := func(order string, at time.Time) {
			t.Helper()
			if err := s.settle.ReleaseOrder(ctx, order, "s", at); err != nil {
				t.Fatal(err)
			}
		}
		wantReleased := func(order string) store.OrderStatement {
			t.Helper()
			got := readStatementOf(t, s, order, sellerReader("s"))
			if got.ReleasedAt == nil || !got.ReleasedAt.Equal(first) {
				t.Fatalf("%s released at %v, want %v", order, got.ReleasedAt, first)
			}
			return got
		}
		settle(t, s, "o", "s", 1000, withBreakdown(1000, 0, 500))
		before := readStatementOf(t, s, "o", sellerReader("s"))
		if before.ReleasedAt != nil {
			t.Fatalf("released at %v before the release", before.ReleasedAt)
		}
		release("o", first)
		after := wantReleased("o")
		release("o", first.Add(time.Hour))
		again := wantReleased("o")
		if !reflect.DeepEqual(timeless(before), timeless(after)) || !reflect.DeepEqual(timeless(after), timeless(again)) {
			t.Fatalf("lines changed: %+v, %+v, %+v", before, after, again)
		}
		release("early", first)
		if got := wantReleased("early"); len(got.Entries) != 0 {
			t.Fatalf("early %+v", got)
		}
		settle(t, s, "early", "s", 1000, withBreakdown(1000, 0, 500))
		if got := wantReleased("early"); len(got.Entries) == 0 {
			t.Fatalf("early after the credit %+v", got)
		}
		if _, err := s.settle.OrderStatement(ctx, "unknown", sellerReader("s")); !errors.Is(err, store.ErrNoStatement) {
			t.Fatalf("unknown order: %v", err)
		}
	})
}

func TestReadingAStatementWritesNothing(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	s := commissionStores(pool)
	tx, _ := settle(t, s, "o", "s", 100000, withBreakdown(100000, 0, 500))
	if _, err := s.settle.BookUndo(ctx, storetest.Undo(tx, "return:r", 40000, "s", 0)); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		t.Helper()
		var out string
		if err := pool.QueryRow(ctx, `SELECT concat_ws(' ', (SELECT count(*) FROM ledger_batches), (SELECT count(*) FROM ledger_entries),
			(SELECT count(*) FROM payment_outbox_events), (SELECT sum(amount) FROM ledger_entries WHERE account = 'seller'),
			(SELECT max(xmin::text::bigint) FROM ledger_batches), (SELECT max(xmin::text::bigint) FROM payment_undos))`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	lines, _, err := s.ledger.ListEntries(ctx, "s", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	before := state()
	for _, reader := range []store.StatementReader{sellerReader("s"), {UserID: "staff", Staff: true}} {
		first := readStatementOf(t, s, "o", reader)
		for range 9 {
			if got := readStatementOf(t, s, "o", reader); !reflect.DeepEqual(got, first) {
				t.Fatalf("%+v then %+v", first, got)
			}
		}
	}
	after, _, err := s.ledger.ListEntries(ctx, "s", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if state() != before || !reflect.DeepEqual(after, lines) {
		t.Fatalf("state %s, was %s", state(), before)
	}
}

func TestTheStatementReadsOnlyItsOrder(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	owner := openPool(t, db.Owner)
	mustExec(t, owner, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id)
		SELECT 'sale:o' || n, 'sale', 's', 'o' || n, 'o' || n FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount)
		SELECT 'sale:o' || n, l.account, l.owner_id, 'o' || n, l.amount FROM generate_series(1, 50000) n,
			(VALUES ('seller', 's', 100), ('buyer_money', '', -100)) AS l (account, owner_id, amount)`)
	mustExec(t, owner, `INSERT INTO cod_sales (order_id, seller_id, cash_amount, xu_amount, voucher_amount)
		SELECT 'o' || n, 's', 1, 0, 0 FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `INSERT INTO released_orders (order_id, seller_id, released_at) SELECT 'o' || n, 's', now() FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `INSERT INTO payment_undos (undo_id, order_id, seller_id, seq, kind, channel, borne_by, before_value, asked_value,
			goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value, goods_paid, goods_undone,
			all_goods_undone, state, code, decided_at)
		SELECT 'u' || n, 'o' || n, 's', 1, 'goodwill', 'seller_cash', 'seller', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false, 'refused', 'invalid_undo', now()
		FROM generate_series(1, 50000) n`)
	mustExec(t, owner, `ANALYZE ledger_batches, ledger_entries, cod_sales, released_orders, payment_undos`)
	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	got := readStatementOf(t, commissionStores(pool), "o7", sellerReader("s"))
	if got.Net != 100 {
		t.Fatalf("statement %+v", got)
	}
	var plans strings.Builder
	selects := 0
	for _, sql := range recorder.sql {
		if strings.HasPrefix(sql, "SELECT") {
			selects++
			plans.WriteString(genericPlan(t, pool, sql))
		}
	}
	plan := plans.String()
	if selects != 3 {
		t.Fatalf("%d reads: %v", selects, recorder.sql)
	}
	for _, index := range []string{"ledger_batches_order_idx", "payment_undos_order_idx"} {
		if !strings.Contains(plan, index) {
			t.Errorf("no read of %s:\n%s", index, plan)
		}
	}
	for _, table := range []string{"ledger_batches", "ledger_entries", "cod_sales", "released_orders", "payment_undos"} {
		if strings.Contains(plan, "Seq Scan on "+table) {
			t.Errorf("%s is read as a whole:\n%s", table, plan)
		}
	}
}
