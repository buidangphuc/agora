package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type adjustWorld struct {
	h    *rpc.Handler
	st   *stores
	corr *fake.InMemoryCorrections
	sink *auditSink
	logs *bytes.Buffer
}

func newAdjustWorld(t *testing.T) *adjustWorld {
	t.Helper()
	st := newStores()
	corr := fake.NewInMemoryCorrections(st.settlement.(*fake.InMemorySettlementLedger), st.wallets)
	return newAdjustWorldWith(t, st, corr, corr)
}

func newAdjustWorldWith(t *testing.T, st *stores, corr *fake.InMemoryCorrections, used store.CorrectionStore) *adjustWorld {
	t.Helper()
	w := &adjustWorld{st: st, corr: corr, sink: &auditSink{}, logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewJSONHandler(w.logs, nil))
	w.h = newHandlerLogged(t, st.service(t, nil, payment.WithCorrections(used)), w.sink, logger)
	return w
}

func (w *adjustWorld) sale(t *testing.T, order, seller string, amount int64) {
	t.Helper()
	if _, err := w.st.ledger.Book(storetest.Sale(order, seller, amount)); err != nil {
		t.Fatal(err)
	}
}

const adjuster = "staff-1"

func adjusterCtx() context.Context {
	return principalCtx(adjuster, auth.TypeUser, staffperm.WalletAdjust)
}

func correction(seller, batch string, amount, expected int64, key string) *paymentv1.CreateAdjustmentRequest {
	return &paymentv1.CreateAdjustmentRequest{
		SellerId: seller, Amount: amount, Reason: paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING,
		IdempotencyKey: key, ExpectedBalance: proto.Int64(expected),
		Target: &paymentv1.CreateAdjustmentRequest_CorrectsBatchId{CorrectsBatchId: batch},
	}
}

func debtCorrection(seller string, reason paymentv1.AdjustmentReason, amount, expected int64, key string) *paymentv1.CreateAdjustmentRequest {
	return &paymentv1.CreateAdjustmentRequest{
		SellerId: seller, Amount: amount, Reason: reason, IdempotencyKey: key, ExpectedBalance: proto.Int64(expected),
	}
}

func itemTarget(rule paymentv1.ReconciliationRule, subject string) *paymentv1.CreateAdjustmentRequest_Item {
	return &paymentv1.CreateAdjustmentRequest_Item{Item: &paymentv1.ReconciliationItem{Rule: rule, SubjectId: subject}}
}

const (
	repaid     = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID
	writtenOff = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF
	wrong      = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING
)

func TestOnlyWalletAdjustOpensCorrections(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", "seller-1", 1000)
	calls := map[string]func(context.Context) error{
		"create": func(ctx context.Context) error {
			_, err := w.h.CreateAdjustment(ctx, correction("seller-1", "sale:order-1", -10, 1000, "k1"))
			return err
		},
		"list": func(ctx context.Context) error {
			_, err := w.h.ListAdjustments(ctx, &paymentv1.ListAdjustmentsRequest{})
			return err
		},
		"items": func(ctx context.Context) error {
			_, err := w.h.ListReconciliationItems(ctx, &paymentv1.ListReconciliationItemsRequest{})
			return err
		},
	}
	for name, call := range calls {
		if err := call(context.Background()); status.Code(err) != codes.Unauthenticated {
			t.Errorf("%s by a visitor: %v", name, err)
		}
		for who, ctx := range map[string]context.Context{
			"the seller": sellerCtx("seller-1"),
			"a viewer":   principalCtx("staff-2", auth.TypeUser, staffperm.WalletView),
			"a service":  principalCtx("svc", auth.TypeService, staffperm.WalletAdjust),
		} {
			if err := call(ctx); status.Code(err) != codes.PermissionDenied {
				t.Errorf("%s by %s: %v", name, who, err)
			}
		}
		if err := call(adjusterCtx()); err != nil {
			t.Errorf("%s by a member with wallet.adjust: %v", name, err)
		}
	}
}

func TestNobodyCorrectsTheOwnWallet(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", adjuster, 1000)
	_, err := w.h.CreateAdjustment(adjusterCtx(), correction(adjuster, "sale:order-1", -10, 1000, "k1"))
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("got %v, want PermissionDenied", err)
	}
	if n := len(w.sink.recorded()); n != 0 {
		t.Errorf("%d audit entries", n)
	}
}

func TestACorrectionNeedsItsFields(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", "seller-1", 1000)
	good := func() *paymentv1.CreateAdjustmentRequest {
		return correction("seller-1", "sale:order-1", -10, 1000, "k1")
	}
	undo := func(id string) *paymentv1.ReconciliationItem {
		return &paymentv1.ReconciliationItem{Rule: paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH, SubjectId: id}
	}
	cases := map[string]func(*paymentv1.CreateAdjustmentRequest){
		"no seller":          func(r *paymentv1.CreateAdjustmentRequest) { r.SellerId = "" },
		"a long seller":      func(r *paymentv1.CreateAdjustmentRequest) { r.SellerId = strings.Repeat("s", 65) },
		"amount 0":           func(r *paymentv1.CreateAdjustmentRequest) { r.Amount = 0 },
		"amount too large":   func(r *paymentv1.CreateAdjustmentRequest) { r.Amount = 1 << 53 },
		"amount too small":   func(r *paymentv1.CreateAdjustmentRequest) { r.Amount = -(1 << 53) },
		"no reason":          func(r *paymentv1.CreateAdjustmentRequest) { r.Reason = 0 },
		"no key":             func(r *paymentv1.CreateAdjustmentRequest) { r.IdempotencyKey = "" },
		"a key with a space": func(r *paymentv1.CreateAdjustmentRequest) { r.IdempotencyKey = "k 1" },
		"no balance":         func(r *paymentv1.CreateAdjustmentRequest) { r.ExpectedBalance = nil },
		"no target":          func(r *paymentv1.CreateAdjustmentRequest) { r.Target = nil },
		"a batch with a space": func(r *paymentv1.CreateAdjustmentRequest) {
			r.Target = &paymentv1.CreateAdjustmentRequest_CorrectsBatchId{CorrectsBatchId: "sale: order-1"}
		},
		"an item without a rule": func(r *paymentv1.CreateAdjustmentRequest) { r.Target = itemTarget(0, "order-1") },
		"a subject with a space": func(r *paymentv1.CreateAdjustmentRequest) {
			r.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH, "order 1/u")
		},
		"a long subject": func(r *paymentv1.CreateAdjustmentRequest) {
			r.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH, strings.Repeat("a", 201))
		},
		"a repayment with a target": func(r *paymentv1.CreateAdjustmentRequest) { r.Reason, r.Amount = repaid, 10 },
		"a repayment below 0":       func(r *paymentv1.CreateAdjustmentRequest) { r.Reason, r.Target = repaid, nil },
		"a write-off with a target": func(r *paymentv1.CreateAdjustmentRequest) { r.Reason, r.Amount = writtenOff, 10 },
		"21 further items": func(r *paymentv1.CreateAdjustmentRequest) {
			for i := range 21 {
				r.AlsoSettles = append(r.AlsoSettles, undo(fmt.Sprintf("o/%d", i)))
			}
		},
		"a further item of order_zero": func(r *paymentv1.CreateAdjustmentRequest) {
			r.AlsoSettles = []*paymentv1.ReconciliationItem{{Rule: paymentv1.ReconciliationRule_RECONCILIATION_RULE_ORDER_ZERO, SubjectId: "o"}}
		},
		"a further item of payout_entry": func(r *paymentv1.CreateAdjustmentRequest) {
			r.AlsoSettles = []*paymentv1.ReconciliationItem{{Rule: paymentv1.ReconciliationRule_RECONCILIATION_RULE_PAYOUT_ENTRY, SubjectId: "p"}}
		},
		"an item named twice": func(r *paymentv1.CreateAdjustmentRequest) {
			r.AlsoSettles = []*paymentv1.ReconciliationItem{undo("o/1"), undo(" o/1 ")}
		},
		"the target as a further item": func(r *paymentv1.CreateAdjustmentRequest) {
			r.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH, "o/1")
			r.AlsoSettles = []*paymentv1.ReconciliationItem{undo("o/1")}
		},
		"a repayment with further items": func(r *paymentv1.CreateAdjustmentRequest) {
			r.Reason, r.Amount, r.Target = repaid, 10, nil
			r.AlsoSettles = []*paymentv1.ReconciliationItem{undo("o/1")}
		},
	}
	for name, spoil := range cases {
		req := good()
		spoil(req)
		if _, err := w.h.CreateAdjustment(adjusterCtx(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := len(w.sink.recorded()); n != 0 {
		t.Errorf("%d audit entries", n)
	}
}

func TestAnUnknownTargetIsNotAudited(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", "seller-1", 1000)
	w.sale(t, "order-2", "seller-2", 1000)
	byItem := correction("seller-1", "", -10, 1000, "k2")
	byItem.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_SETTLEMENT_ENTRY, "order-9")
	for _, req := range []*paymentv1.CreateAdjustmentRequest{correction("seller-1", "sale:order-9", -10, 1000, "k1"), byItem} {
		_, err := w.h.CreateAdjustment(adjusterCtx(), req)
		wantRefusal(t, "unknown target", err, codes.FailedPrecondition, "ADJUSTMENT_TARGET_UNKNOWN")
	}
	if n := len(w.sink.recorded()); n != 0 {
		t.Fatalf("%d audit entries for targets that do not exist", n)
	}
	_, err := w.h.CreateAdjustment(adjusterCtx(), correction("seller-1", "sale:order-2", -10, 1000, "k3"))
	wantRefusal(t, "batch of another seller", err, codes.FailedPrecondition, "ADJUSTMENT_TARGET_UNKNOWN")
	if n := len(w.sink.recorded()); n != 1 {
		t.Errorf("%d audit entries, want 1", n)
	}
}

func TestAnUnknownSellerIsNotAudited(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", "seller-1", 1000)
	for _, reason := range []paymentv1.AdjustmentReason{repaid, writtenOff} {
		_, err := w.h.CreateAdjustment(adjusterCtx(), debtCorrection("pasted-text", reason, 10, 0, "k-"+reason.String()))
		wantRefusal(t, reason.String(), err, codes.FailedPrecondition, "ADJUSTMENT_TARGET_UNKNOWN")
	}
	if n := len(w.sink.recorded()); n != 0 {
		t.Errorf("%d audit entries for a seller who does not exist", n)
	}
	list, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{})
	if err != nil || len(list.GetAdjustments()) != 0 {
		t.Errorf("list %v, %v, want nothing booked", list, err)
	}
}

func TestACorrectionIsAuditedFirst(t *testing.T) {
	const seller = "seller-hidden"
	w := newAdjustWorld(t)
	w.sale(t, "order-0", seller, 1000)
	w.sink.err = errors.New("audit down")
	req := debtCorrection(seller, repaid, 987654, 1000, "key-a")
	_, err := w.h.CreateAdjustment(adjusterCtx(), req)
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("got %v, want Unavailable", err)
	}
	list, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{})
	if err != nil || len(list.GetAdjustments()) != 0 {
		t.Fatalf("list %v, %v, want nothing booked", list, err)
	}
	w.sink.err = nil
	if _, err := w.h.CreateAdjustment(adjusterCtx(), req); err != nil {
		t.Fatal(err)
	}
	events := w.sink.recorded()
	if len(events) != 1 {
		t.Fatalf("%d audit entries", len(events))
	}
	ev := events[0]
	want := map[string]string{"reason": repaid.String(), "amount": "987654", "key": "key-a"}
	if ev.Action != "payment.wallet_adjust" || ev.TargetType != "user" || ev.TargetID != seller || ev.ActorID != adjuster ||
		fmt.Sprint(ev.Metadata) != fmt.Sprint(want) {
		t.Errorf("audit entry %+v", ev)
	}
	logs := w.logs.String()
	if !strings.Contains(logs, "wallet corrected") || strings.Contains(logs, seller) || strings.Contains(logs, "987654") {
		t.Errorf("log: %s", logs)
	}

	w.sale(t, "order-1", "seller-1", 1000)
	byItem := correction("seller-1", "", -10, 1000, "key-b")
	byItem.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_SETTLEMENT_ENTRY, "order-1")
	byItem.AlsoSettles = []*paymentv1.ReconciliationItem{{Rule: paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH, SubjectId: "order-1/u"}}
	w.corr.PutItem(fake.Item{Rule: store.RuleSettlementEntry, ID: "order-1", FirstSeen: time.Now(), LastSeen: time.Now()})
	_, _ = w.h.CreateAdjustment(adjusterCtx(), byItem)
	_, _ = w.h.CreateAdjustment(adjusterCtx(), correction("seller-1", "sale:order-1", -10, 1000, "key-c"))
	events = w.sink.recorded()[1:]
	item := map[string]string{"reason": wrong.String(), "amount": "-10", "key": "key-b", "rule": "settlement_entry", "subject": "order-1", "also_settles": "1"}
	batch := map[string]string{"reason": wrong.String(), "amount": "-10", "key": "key-c", "batch": "sale:order-1"}
	if len(events) != 2 || fmt.Sprint(events[0].Metadata) != fmt.Sprint(item) || fmt.Sprint(events[1].Metadata) != fmt.Sprint(batch) {
		t.Errorf("audit entries %+v", events)
	}
}

func TestEachRefusedCorrectionSaysWhy(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", "seller-1", 1000)
	w.sale(t, "order-2", "seller-2", 1000)
	w.sale(t, "order-4", "seller-1", 1000)
	send := func(req *paymentv1.CreateAdjustmentRequest) error {
		_, err := w.h.CreateAdjustment(adjusterCtx(), req)
		return err
	}
	if err := w.st.settlement.ReleaseOrder(context.Background(), "order-1", "seller-1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := send(correction("seller-1", "sale:order-1", -100, 2000, "k1")); err != nil {
		t.Fatal(err)
	}
	long := time.Now().Add(-48 * time.Hour)
	w.corr.PutCashSale("order-3", "seller-1")
	w.corr.PutItem(fake.Item{Rule: store.RuleSettlementEntry, ID: "order-3", FirstSeen: long, LastSeen: time.Now()})
	w.corr.PutItem(fake.Item{Rule: store.RuleOrderZero, ID: "order-4", FirstSeen: long, LastSeen: time.Now()})
	w.corr.PutItem(fake.Item{Rule: store.RuleUndoBatch, ID: "order-4/u4", FirstSeen: long, LastSeen: time.Now()})
	missing := correction("seller-1", "", -1, 1900, "k5")
	missing.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_SETTLEMENT_ENTRY, "order-3")
	other := correction("seller-1", "", -1, 1900, "k4")
	other.Target = itemTarget(paymentv1.ReconciliationRule_RECONCILIATION_RULE_ORDER_ZERO, "order-4")
	w.st.ledger.Erase("seller-3")

	type refusal struct {
		name, reason string
		code         codes.Code
		req          *paymentv1.CreateAdjustmentRequest
	}
	check := func(all []refusal) {
		t.Helper()
		ids := regexp.MustCompile(`seller-|order-|sale:|\d`)
		for _, c := range all {
			err := send(c.req)
			wantRefusal(t, c.name, err, c.code, c.reason)
			if msg := status.Convert(err).Message(); ids.MatchString(msg) {
				t.Errorf("%s: the message %q has an id or an amount", c.name, msg)
			}
		}
	}
	failed := codes.FailedPrecondition
	check([]refusal{
		{"key", "ADJUSTMENT_KEY_TAKEN", codes.AlreadyExists, correction("seller-1", "sale:order-1", -200, 2000, "k1")},
		{"target", "ADJUSTMENT_TARGET_UNKNOWN", failed, correction("seller-1", "sale:order-2", -1, 1900, "k2")},
		{"already made", "ADJUSTMENT_ALREADY_MADE", failed, correction("seller-1", "sale:order-1", -1, 1900, "k3")},
		{"other item", "ADJUSTMENT_OTHER_ITEM_OPEN", failed, other},
		{"booking", "ADJUSTMENT_BOOKING_MISSING", failed, missing},
		{"balance", "ADJUSTMENT_BALANCE_CHANGED", failed, debtCorrection("seller-1", repaid, 1, 12345, "k6")},
		{"above debt", "ADJUSTMENT_ABOVE_DEBT", failed, debtCorrection("seller-2", writtenOff, 1, 1000, "k7")},
		{"erased", "ADJUSTMENT_SELLER_ERASED", failed, correction("seller-3", "sale:order-1", 1, 0, "k8")},
	})
	payout := bankReq("seller-1", 100)
	if _, err := w.h.RequestPayout(sellerCtx("seller-1"), payout); err != nil {
		t.Fatal(err)
	}
	check([]refusal{{"payout", "ADJUSTMENT_PAYOUT_OPEN", failed, debtCorrection("seller-1", writtenOff, 1, 1800, "k9")}})
}

func TestTheListOfCorrectionsNamesNoPersonWhoDecided(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-1", "seller-1", 1000)
	w.sale(t, "order-2", "seller-2", 1000)
	balance := int64(1000)
	req := correction("seller-1", "sale:order-1", -10, balance, "k1")
	created, err := w.h.CreateAdjustment(adjusterCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	first := created.GetAdjustment()
	if first.GetId() == "" || first.GetOrderId() != "order-1" || first.GetCorrectsBatchId() != "sale:order-1" ||
		first.GetAmount() != -10 || first.GetReason() != wrong || first.GetItem() != nil || created.GetAlreadyBooked() {
		t.Errorf("created %v", created)
	}
	again, err := w.h.CreateAdjustment(adjusterCtx(), req)
	if err != nil || !again.GetAlreadyBooked() || again.GetAdjustment().GetId() != first.GetId() {
		t.Errorf("repeat %v, %v", again, err)
	}
	for i := range 4 {
		time.Sleep(time.Millisecond)
		if _, err := w.h.CreateAdjustment(adjusterCtx(), debtCorrection("seller-2", repaid, 1, int64(1000+i), fmt.Sprintf("r%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	for seller, want := range map[string]int{"": 5, "seller-2": 4} {
		seen, cursor := map[string]bool{}, ""
		var last time.Time
		for {
			res, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{
				SellerId: seller, Page: &commonv1.PageRequest{PageSize: 2, Cursor: cursor},
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.GetPage().GetTotal() != int64(want) {
				t.Errorf("total %d, want %d", res.GetPage().GetTotal(), want)
			}
			raw, err := protojson.Marshal(res)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), adjuster) || strings.Contains(string(raw), logx.PrincipalFP(adjuster)) {
				t.Errorf("the list names who decided: %s", raw)
			}
			for _, a := range res.GetAdjustments() {
				at := a.GetCreatedAt().AsTime()
				if seen[a.GetId()] || (!last.IsZero() && at.After(last)) {
					t.Errorf("%s twice or out of order", a.GetId())
				}
				seen[a.GetId()], last = true, at
			}
			if cursor = res.GetPage().GetNextCursor(); cursor == "" {
				break
			}
		}
		if len(seen) != want {
			t.Errorf("%q: %d listed, want %d", seller, len(seen), want)
		}
	}
}

func TestACursorOfAnotherListIsRefused(t *testing.T) {
	w := newAdjustWorld(t)
	w.sale(t, "order-9", "seller-1", 1000)
	seen := time.Now().Add(-48 * time.Hour)
	for _, order := range []string{"order-1", "order-2", "order-3"} {
		w.corr.PutItem(fake.Item{Rule: store.RuleUndoBatch, ID: order + "/u:1", FirstSeen: seen, LastSeen: time.Now()})
	}
	for i := range 2 {
		if _, err := w.h.CreateAdjustment(adjusterCtx(), debtCorrection("seller-1", repaid, 1, int64(1000+i), fmt.Sprintf("r%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	var subjects []string
	cursor, itemCursor := "", ""
	for {
		res, err := w.h.ListReconciliationItems(adjusterCtx(), &paymentv1.ListReconciliationItemsRequest{Page: &commonv1.PageRequest{PageSize: 1, Cursor: cursor}})
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range res.GetItems() {
			if it.GetItem().GetRule() != paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNDO_BATCH || !it.GetCompareAgain() || it.GetFirstSeen() == nil {
				t.Errorf("item %v", it)
			}
			subjects = append(subjects, it.GetItem().GetSubjectId())
		}
		if res.GetPage().GetTotal() != 3 {
			t.Errorf("total %d", res.GetPage().GetTotal())
		}
		if cursor = res.GetPage().GetNextCursor(); cursor == "" {
			break
		}
		itemCursor = cursor
	}
	if strings.Join(subjects, ",") != "order-1/u:1,order-2/u:1,order-3/u:1" {
		t.Errorf("items %v", subjects)
	}
	list, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{Page: &commonv1.PageRequest{PageSize: 1}})
	if err != nil {
		t.Fatal(err)
	}
	correctionCursor := list.GetPage().GetNextCursor()
	page := func(c string) *commonv1.PageRequest { return &commonv1.PageRequest{Cursor: c} }
	view := principalCtx("staff-2", auth.TypeUser, staffperm.WalletView)
	for name, call := range map[string]func() error{
		"a broken cursor": func() error {
			_, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{Page: page("%%%")})
			return err
		},
		"items for corrections": func() error {
			_, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{Page: page(itemCursor)})
			return err
		},
		"corrections for items": func() error {
			_, err := w.h.ListReconciliationItems(adjusterCtx(), &paymentv1.ListReconciliationItemsRequest{Page: page(correctionCursor)})
			return err
		},
		"corrections for debts": func() error {
			_, err := w.h.ListSellerDebts(view, &paymentv1.ListSellerDebtsRequest{Page: page(correctionCursor)})
			return err
		},
	} {
		if err := call(); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
}

type brokenCorrections struct {
	store.CorrectionStore
	err error
}

func (b brokenCorrections) TargetExists(context.Context, store.AdjustmentAsked) (bool, error) {
	return true, nil
}

func (b brokenCorrections) CreateAdjustment(context.Context, store.AdjustmentAsked) (store.AdjustmentResult, error) {
	return store.AdjustmentResult{}, b.err
}

func (b brokenCorrections) ListAdjustments(context.Context, string, store.ListPosition, int) ([]store.Adjustment, int64, error) {
	return nil, 0, b.err
}

func (b brokenCorrections) ListOpenDebts(context.Context, store.ListPosition, int) ([]store.OpenDebt, int64, error) {
	return nil, 0, b.err
}

func (b brokenCorrections) ListOpenItems(context.Context, store.ItemFilter, store.ListPosition, int) ([]store.OpenItem, int64, error) {
	return nil, 0, b.err
}

func TestAnInternalErrorRepeatsNothing(t *testing.T) {
	broken := &brokenCorrections{err: fmt.Errorf("query batch sale:order-77: %w", errors.New("connection broken"))}
	st := newStores()
	w := newAdjustWorldWith(t, st, nil, broken)
	view := principalCtx("staff-2", auth.TypeUser, staffperm.WalletView)
	calls := map[string]func() error{
		"create": func() error {
			_, err := w.h.CreateAdjustment(adjusterCtx(), correction("seller-secret", "sale:order-77", -10, 0, "k1"))
			return err
		},
		"list": func() error {
			_, err := w.h.ListAdjustments(adjusterCtx(), &paymentv1.ListAdjustmentsRequest{SellerId: "seller-secret"})
			return err
		},
		"items": func() error {
			_, err := w.h.ListReconciliationItems(adjusterCtx(), &paymentv1.ListReconciliationItemsRequest{SellerId: "seller-secret"})
			return err
		},
		"debts": func() error {
			_, err := w.h.ListSellerDebts(view, &paymentv1.ListSellerDebtsRequest{})
			return err
		},
	}
	for name, call := range calls {
		w.logs.Reset()
		if name != "debts" {
			broken.err = fmt.Errorf("query batch sale:order-77 of seller-secret: %w", errors.New("connection broken"))
		} else {
			broken.err = fmt.Errorf("query batch sale:order-77: %w", errors.New("connection broken"))
		}
		wantStatus(t, call(), codes.Internal, "internal error")
		logs := w.logs.String()
		if !strings.Contains(logs, "connection broken") || strings.Contains(logs, "order-77") || strings.Contains(logs, "seller-secret") {
			t.Errorf("%s: log %s", name, logs)
		}
	}
}
