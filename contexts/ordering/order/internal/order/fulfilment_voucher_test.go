package order_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

var onlineMethod = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type fulPromo struct {
	*msPromo
	cmu        sync.Mutex
	commitIDs  []string
	releaseIDs []string
	commitErr  error
	releaseErr error

	commitRefused  bool
	releaseRefused bool
	commitFailFor  map[string]error
}

func newFulPromo() *fulPromo { return &fulPromo{msPromo: newMsPromo(msCatalog())} }

func (p *fulPromo) CommitReservation(_ context.Context, in *promotionv1.CommitReservationRequest, _ ...grpc.CallOption) (*promotionv1.CommitReservationResponse, error) {
	p.cmu.Lock()
	defer p.cmu.Unlock()
	p.commitIDs = append(p.commitIDs, in.GetReservationId())
	if err := p.commitFailFor[in.GetReservationId()]; err != nil {
		return nil, err
	}
	if p.commitErr != nil {
		return nil, p.commitErr
	}
	return &promotionv1.CommitReservationResponse{Committed: !p.commitRefused}, nil
}

func (p *fulPromo) ReleaseReservation(ctx context.Context, in *promotionv1.ReleaseReservationRequest, o ...grpc.CallOption) (*promotionv1.ReleaseReservationResponse, error) {
	p.cmu.Lock()
	p.releaseIDs = append(p.releaseIDs, in.GetReservationId())
	err, refused := p.releaseErr, p.releaseRefused
	p.cmu.Unlock()
	if err != nil {
		return nil, err
	}
	resp, rerr := p.msPromo.ReleaseReservation(ctx, in, o...)
	if rerr == nil && refused {
		resp = &promotionv1.ReleaseReservationResponse{Released: false}
	}
	return resp, rerr
}

func (p *fulPromo) setErrors(commit, release error) {
	p.cmu.Lock()
	defer p.cmu.Unlock()
	p.commitErr, p.releaseErr = commit, release
}

func (p *fulPromo) commits() []string {
	p.cmu.Lock()
	defer p.cmu.Unlock()
	return append([]string(nil), p.commitIDs...)
}

func (p *fulPromo) releases() []string {
	p.cmu.Lock()
	defer p.cmu.Unlock()
	return append([]string(nil), p.releaseIDs...)
}

func countOf(ids []string, id string) int {
	n := 0
	for _, x := range ids {
		if x == id {
			n++
		}
	}
	return n
}

var errPromotionDown = status.Error(codes.Unavailable, "promotion down")

type settleRig struct {
	orders *fake.InMemoryOrderRepository
	promo  *fulPromo
	svc    *order.OrderService
	logs   *syncBuf
}

func newSettleRig(t *testing.T) *settleRig {
	t.Helper()
	r := &settleRig{
		orders: fake.NewInMemoryOrderRepository(),
		promo:  newFulPromo(),
		logs:   &syncBuf{},
	}
	logger := slog.New(slog.NewTextHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r.svc = newSvc(t, r.orders, nil, nil, nil, nil, nil, logger,
		order.WithPromotionClient(r.promo),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	return r
}

func (r *settleRig) place(t *testing.T, st store.OrderStatus, method int32, mut ...func(*store.Order)) store.Order {
	t.Helper()
	o := store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", Status: st, PaymentMethod: method,
		TotalAmount: 5000, Currency: "VND", VoucherCode: "V", CheckoutID: "chk_1",
		Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1, UnitPrice: 5000}},
	}
	for _, m := range mut {
		m(&o)
	}
	created, err := r.orders.CreateOrder(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func (r *settleRig) get(t *testing.T, id string) store.Order {
	t.Helper()
	o, err := r.orders.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func withPlatform(o *store.Order) { o.PlatformVoucherCode = "P" }

func overdue(o *store.Order) {
	past := time.Now().Add(-time.Hour)
	o.AutoCompleteAt = &past
}

func TestConfirmReceiptCommitsCODVouchers(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod, withPlatform)

	got, err := r.svc.ConfirmReceipt(context.Background(), o.ID)
	if err != nil || got.Status != store.OrderStatusCompleted {
		t.Fatalf("confirm: %v %+v", err, got)
	}
	commits := r.promo.commits()
	if len(commits) != 2 || countOf(commits, o.ID) != 1 || countOf(commits, "platform:chk_1") != 1 {
		t.Fatalf("commits = %v, want the order id and platform:chk_1 once each", commits)
	}
	if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
		t.Fatalf("state after a successful inline commit = %d, want 0", s)
	}
}

func TestSellerCompletionCommitsCODVoucher(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)

	if _, err := r.svc.UpdateOrderStatus(context.Background(), o.ID, order.ActorSeller, store.OrderStatusCompleted, ""); err != nil {
		t.Fatal(err)
	}
	if commits := r.promo.commits(); len(commits) != 1 || commits[0] != o.ID {
		t.Fatalf("commits = %v, want [%s]", commits, o.ID)
	}
}

func TestAutoCompleteCommitsCODVoucherOnce(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod, overdue)

	if n, err := r.svc.AutoCompleteShipped(context.Background(), time.Now()); err != nil || n != 1 {
		t.Fatalf("auto-complete: %d %v", n, err)
	}
	if commits := r.promo.commits(); len(commits) != 1 || commits[0] != o.ID {
		t.Fatalf("commits = %v, want [%s]", commits, o.ID)
	}
	r.svc.SweepLifecycle(context.Background(), time.Now())
	if commits := r.promo.commits(); len(commits) != 1 {
		t.Fatalf("a second sweep must not commit again: %v", commits)
	}
}

func TestConfirmReceiptOnlineOrderCommitsNothing(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusShipped, onlineMethod, withPlatform)

	got, err := r.svc.ConfirmReceipt(context.Background(), o.ID)
	if err != nil || got.Status != store.OrderStatusCompleted {
		t.Fatalf("confirm: %v %+v", err, got)
	}
	if commits := r.promo.commits(); len(commits) != 0 {
		t.Fatalf("an online order must not commit on completion: %v", commits)
	}
}

func TestConcurrentCODCompletionCommitsOnce(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod, overdue)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _ = r.svc.ConfirmReceipt(context.Background(), o.ID)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = r.svc.AutoCompleteShipped(context.Background(), time.Now())
		}()
	}
	close(start)
	wg.Wait()

	if n := countOf(r.promo.commits(), o.ID); n != 1 {
		t.Fatalf("shop voucher commits = %d, want exactly 1", n)
	}
}

func TestCODCommitFailureDoesNotFailCompletion(t *testing.T) {
	r := newSettleRig(t)
	r.promo.setErrors(errPromotionDown, nil)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)

	got, err := r.svc.ConfirmReceipt(context.Background(), o.ID)
	if err != nil || got.Status != store.OrderStatusCompleted {
		t.Fatalf("confirm must succeed: %v %+v", err, got)
	}
	if s := r.get(t, o.ID); s.Status != store.OrderStatusCompleted || s.VoucherSettleState != store.VoucherSettleCommit {
		t.Fatalf("order = %+v, want Completed with the commit still owed", s)
	}
}

func TestCODCompletionsCommitPlatformVoucherIdempotently(t *testing.T) {
	r := newSettleRig(t)
	a := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod, withPlatform)
	b := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod, withPlatform, func(o *store.Order) { o.SellerID = "seller_2" })

	for _, id := range []string{a.ID, b.ID} {
		if _, err := r.svc.ConfirmReceipt(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	commits := r.promo.commits()
	if n := countOf(commits, "platform:chk_1"); n != 2 {
		t.Fatalf("platform commits = %d, want one per completion (2): %v", n, commits)
	}
	if countOf(commits, a.ID) != 1 || countOf(commits, b.ID) != 1 {
		t.Fatalf("shop commits = %v", commits)
	}
}

func TestCancelOrderReleasesBoundVoucherHold(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusPending, store.CodPaymentMethod)

	got, err := r.svc.CancelOrder(context.Background(), o.ID)
	if err != nil || got.Status != store.OrderStatusCancelled {
		t.Fatalf("cancel: %v %+v", err, got)
	}
	if rel := r.promo.releases(); len(rel) != 1 || rel[0] != o.ID {
		t.Fatalf("releases = %v, want [%s]", rel, o.ID)
	}
	if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
		t.Fatalf("state after a successful inline release = %d, want 0", s)
	}
}

func TestSweepSettlesCODCommitAfterInlineFailure(t *testing.T) {
	r := newSettleRig(t)
	r.promo.setErrors(errPromotionDown, nil)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)

	got, err := r.svc.ConfirmReceipt(context.Background(), o.ID)
	if err != nil || got.Status != store.OrderStatusCompleted || got.VoucherSettleState != store.VoucherSettleCommit {
		t.Fatalf("confirm: %v %+v", err, got)
	}
	r.promo.setErrors(nil, nil)
	before := countOf(r.promo.commits(), o.ID)

	r.svc.SweepLifecycle(context.Background(), time.Now())

	if n := countOf(r.promo.commits(), o.ID) - before; n != 1 {
		t.Fatalf("sweep commits of the order = %d, want 1", n)
	}
	if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
		t.Fatalf("state after the sweep = %d, want 0", s)
	}
}

func TestSweepSettlesOnlinePaidCommitAfterInlineFailure(t *testing.T) {
	r := newSettleRig(t)
	o := r.place(t, store.OrderStatusPending, onlineMethod, withPlatform)
	paid, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, "")
	if err != nil || paid.VoucherSettleState != store.VoucherSettleCommit {
		t.Fatalf("pay: %v %+v", err, paid)
	}

	r.svc.SweepLifecycle(context.Background(), time.Now())

	commits := r.promo.commits()
	if countOf(commits, o.ID) != 1 || countOf(commits, "platform:chk_1") != 1 {
		t.Fatalf("commits = %v, want the order and platform hold once", commits)
	}
	if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
		t.Fatalf("state after the sweep = %d, want 0", s)
	}
}

func TestSweepSettlesCancelReleaseAfterInlineFailure(t *testing.T) {
	t.Run("buyer cancel", func(t *testing.T) {
		r := newSettleRig(t)
		r.promo.setErrors(nil, errPromotionDown)
		o := r.place(t, store.OrderStatusPending, onlineMethod)

		got, err := r.svc.CancelOrder(context.Background(), o.ID)
		if err != nil || got.Status != store.OrderStatusCancelled {
			t.Fatalf("cancel must succeed: %v %+v", err, got)
		}
		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleRelease {
			t.Fatalf("state = %d, want the release owed", s)
		}
		r.promo.setErrors(nil, nil)
		before := countOf(r.promo.releases(), o.ID)

		r.svc.SweepLifecycle(context.Background(), time.Now())

		if n := countOf(r.promo.releases(), o.ID) - before; n != 1 {
			t.Fatalf("sweep releases = %d, want 1", n)
		}
		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
			t.Fatalf("state after the sweep = %d, want 0", s)
		}
	})
	t.Run("expired unpaid order", func(t *testing.T) {
		r := newSettleRig(t)
		r.promo.setErrors(nil, errPromotionDown)
		due := time.Now().Add(-time.Hour)
		o := r.place(t, store.OrderStatusPending, onlineMethod, func(o *store.Order) { o.PaymentDueAt = &due })

		r.svc.SweepLifecycle(context.Background(), time.Now())
		if got := r.get(t, o.ID); got.Status != store.OrderStatusCancelled || got.VoucherSettleState != store.VoucherSettleRelease {
			t.Fatalf("after the first sweep: %+v", got)
		}
		r.promo.setErrors(nil, nil)
		before := countOf(r.promo.releases(), o.ID)

		r.svc.SweepLifecycle(context.Background(), time.Now())

		if n := countOf(r.promo.releases(), o.ID) - before; n != 1 {
			t.Fatalf("sweep releases = %d, want 1", n)
		}
		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
			t.Fatalf("state after the second sweep = %d, want 0", s)
		}
	})
}

func TestSweepRetriesVoucherSettlementUntilSuccess(t *testing.T) {
	r := newSettleRig(t)
	r.promo.setErrors(errPromotionDown, nil)
	o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)
	if _, err := r.svc.ConfirmReceipt(context.Background(), o.ID); err != nil {
		t.Fatal(err)
	}

	for tick := 1; tick <= 3; tick++ {
		r.svc.SweepLifecycle(context.Background(), time.Now())
		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleCommit {
			t.Fatalf("tick %d: state = %d, want it kept at commit owed", tick, s)
		}
	}
	r.promo.setErrors(nil, nil)
	r.svc.SweepLifecycle(context.Background(), time.Now())
	if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
		t.Fatalf("first healthy tick: state = %d, want 0", s)
	}
}

func TestSweepTreatsRefusedCommitAsSettled(t *testing.T) {
	t.Run("commit answered committed=false", func(t *testing.T) {
		r := newSettleRig(t)
		r.promo.commitRefused = true
		o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)
		if _, err := r.svc.ConfirmReceipt(context.Background(), o.ID); err != nil {
			t.Fatal(err)
		}

		r.svc.SweepLifecycle(context.Background(), time.Now())

		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
			t.Fatalf("state = %d, want 0 after a refused commit", s)
		}
		logs := r.logs.String()
		if !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "refused") {
			t.Fatalf("want a refusal warning, got:\n%s", logs)
		}
		if strings.Contains(logs, "buyer_1") {
			t.Fatalf("the warning must not carry a user id:\n%s", logs)
		}
	})
	t.Run("release answered released=false", func(t *testing.T) {
		r := newSettleRig(t)
		r.promo.releaseRefused = true
		o := r.place(t, store.OrderStatusPending, onlineMethod)
		if _, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCancelled, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}

		r.svc.SweepLifecycle(context.Background(), time.Now())

		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleNone {
			t.Fatalf("state = %d, want 0 after a refused release", s)
		}
		if logs := r.logs.String(); !strings.Contains(logs, "level=WARN") || !strings.Contains(logs, "refused") {
			t.Fatalf("want a refusal warning, got:\n%s", logs)
		}
	})
	t.Run("transport error keeps the marker", func(t *testing.T) {
		r := newSettleRig(t)
		r.promo.setErrors(errPromotionDown, nil)
		o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)
		if _, err := r.svc.ConfirmReceipt(context.Background(), o.ID); err != nil {
			t.Fatal(err)
		}

		r.svc.SweepLifecycle(context.Background(), time.Now())

		if s := r.get(t, o.ID).VoucherSettleState; s != store.VoucherSettleCommit {
			t.Fatalf("state = %d, want the commit still owed", s)
		}
	})
}

func TestSweepSettleAdvancesPastFailingRows(t *testing.T) {
	r := newSettleRig(t)
	const failing = 105
	ids := make([]string, 0, failing)
	fail := map[string]error{}
	for i := 0; i < failing; i++ {
		o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)
		if _, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); err != nil {
			t.Fatal(err)
		}
		fail[o.ID] = status.Error(codes.Internal, "promotion fails for this hold")
		ids = append(ids, o.ID)
	}
	late := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)
	if _, err := r.orders.UpdateOrderStatusFrom(context.Background(), late.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); err != nil {
		t.Fatal(err)
	}
	r.promo.cmu.Lock()
	r.promo.commitFailFor = fail
	r.promo.cmu.Unlock()

	r.svc.SweepLifecycle(context.Background(), time.Now())

	if s := r.get(t, late.ID).VoucherSettleState; s != store.VoucherSettleNone {
		t.Fatalf("the row behind %d failing rows has state %d, want 0", failing, s)
	}
	if s := r.get(t, ids[0]).VoucherSettleState; s != store.VoucherSettleCommit {
		t.Fatalf("a failing row has state %d, want its commit still owed", s)
	}
}

func (r *fulRig) sagaOf(t *testing.T, id string) store.Saga {
	t.Helper()
	sg, err := r.inner.GetSaga(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return sg
}

func TestSweepReleasesVoucherHoldsLeftByCompensation(t *testing.T) {
	r := newFulRig(t, nil, "")
	r.promo.bindErr = errPromotionDown
	r.promo.setErrors(nil, errPromotionDown)

	_, err := r.checkout(shopAndPlatform())
	if !errors.Is(err, order.ErrPromotionUnavailable) {
		t.Fatalf("err = %v, want ErrPromotionUnavailable", err)
	}
	sagaID := r.sagas.lastSagaID()
	sg := r.sagaOf(t, sagaID)
	if len(sg.VoucherHolds) != 2 || sg.Status != store.SagaStatusPending {
		t.Fatalf("saga after a failed release: holds %v status %v, want 2 recorded holds and PENDING", sg.VoucherHolds, sg.Status)
	}
	r.promo.setErrors(nil, nil)

	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	rel := r.promo.releases()
	for _, id := range sg.VoucherHolds {
		if countOf(rel, id) < 2 {
			t.Fatalf("hold %s releases = %v, want a retry by the sweep after the failed one", id, rel)
		}
	}
	after := r.sagaOf(t, sagaID)
	if len(after.VoucherHolds) != 0 || after.Status != store.SagaStatusCompensated {
		t.Fatalf("saga after the sweep: holds %v status %v, want none and COMPENSATED", after.VoucherHolds, after.Status)
	}
}

func TestSweepReleasesBoundHoldsOfStaleSagaWithoutOrders(t *testing.T) {
	r := newFulRig(t, nil, "")
	ctx := context.Background()
	sg, _, err := r.inner.CreateSaga(ctx, store.Saga{BuyerID: "buyer_1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.inner.RecordVoucherHolds(ctx, sg.ID, []string{"hold-shop", "platform:" + sg.ID}); err != nil {
		t.Fatal(err)
	}
	r.promo.setErrors(nil, errPromotionDown)
	if _, err := r.svc.SweepExpiredReservations(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := r.sagaOf(t, sg.ID); got.Status != store.SagaStatusPending || len(got.VoucherHolds) != 2 {
		t.Fatalf("saga with failing releases: status %v holds %v, want PENDING and both holds kept", got.Status, got.VoucherHolds)
	}
	r.promo.setErrors(nil, nil)

	if _, err := r.svc.SweepExpiredReservations(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	rel := r.promo.releases()
	if countOf(rel, "hold-shop") < 1 || countOf(rel, "platform:"+sg.ID) < 1 {
		t.Fatalf("releases = %v, want both recorded holds", rel)
	}
	got := r.sagaOf(t, sg.ID)
	if got.Status != store.SagaStatusCompensated || len(got.VoucherHolds) != 0 {
		t.Fatalf("saga after the sweep: status %v holds %v, want COMPENSATED and none", got.Status, got.VoucherHolds)
	}
}

func TestSweepKeepsHoldsOfCompletedSaga(t *testing.T) {
	r := newFulRig(t, nil, "")
	got, err := r.checkout(shopAndPlatform())
	if err != nil || len(got) != 2 {
		t.Fatalf("checkout: %v %d", err, len(got))
	}
	sagaID := r.sagas.lastSagaID()

	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if rel := r.promo.releases(); len(rel) != 0 {
		t.Fatalf("releases = %v, want none for a completed checkout", rel)
	}
	sg := r.sagaOf(t, sagaID)
	if sg.Status != store.SagaStatusCompleted || len(sg.VoucherHolds) != 2 {
		t.Fatalf("saga: status %v holds %v, want COMPLETED with its holds untouched", sg.Status, sg.VoucherHolds)
	}
}

type probePlacer struct {
	inner store.OrderPlacer
	promo *fulPromo
	mu    sync.Mutex
	calls int
	binds int
}

func (p *probePlacer) PlaceOrders(ctx context.Context, sagaID string, placed []store.PlacedOrder) ([]store.Order, error) {
	p.mu.Lock()
	p.calls++
	p.binds = len(p.promo.bindCalls())
	p.mu.Unlock()
	return p.inner.PlaceOrders(ctx, sagaID, placed)
}

type pendingStuckSagas struct{ store.SagaRepository }

func (p pendingStuckSagas) UpdateReservationStatus(ctx context.Context, id string, st store.ReservationStatus) error {
	if st == store.ReservationStatusReserved {
		return errors.New("db write failed")
	}
	return p.SagaRepository.UpdateReservationStatus(ctx, id, st)
}

type fulRig struct {
	domain *upstreamtest.Domain
	orders *fake.InMemoryOrderRepository
	sagas  *recordingSagaRepo
	inner  *fake.InMemorySagaRepository
	cart   *fakeCartRepo
	promo  *fulPromo
	placer *probePlacer
	svc    *order.OrderService
	logs   *syncBuf
}

func newFulRig(t *testing.T, wrap func(store.SagaRepository) store.SagaRepository, placerMode string) *fulRig {
	t.Helper()
	r := &fulRig{
		domain: upstreamtest.NewDomain(map[string]int32{"lst_a": 10, "lst_b": 5}),
		orders: fake.NewInMemoryOrderRepository(),
		inner:  fake.NewInMemorySagaRepository(),
		promo:  newFulPromo(),
		logs:   &syncBuf{},
		cart: &fakeCartRepo{items: []store.CartItem{
			{ID: "ci_b", ListingID: "lst_b", Quantity: 1, SellerID: "sb", UnitPrice: 2000},
			{ID: "ci_a", ListingID: "lst_a", Quantity: 2, SellerID: "sa", UnitPrice: 1000},
		}},
	}
	var base store.SagaRepository = r.inner
	if wrap != nil {
		base = wrap(base)
	}
	r.sagas = &recordingSagaRepo{SagaRepository: base}
	var placer store.OrderPlacer = fake.NewInMemoryOrderPlacer(r.orders, r.inner)
	if placerMode != "" {
		placer = faultyPlacer{inner: placer, mode: placerMode}
	}
	r.placer = &probePlacer{inner: placer, promo: r.promo}
	logger := slog.New(slog.NewTextHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r.svc = newSvc(t, r.orders, r.cart, nil, nil, r.domain, nil, logger,
		order.WithSagaRepository(r.sagas),
		order.WithOrderPlacer(r.placer),
		order.WithPromotionClient(r.promo),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	return r
}

func shopAndPlatform() order.CheckoutOption {
	return order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, "PLAT")
}

func (r *fulRig) checkout(opts ...order.CheckoutOption) ([]store.Order, error) {
	return r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", opts...)
}

func (r *fulRig) assertUntouched(t *testing.T) {
	t.Helper()
	os, err := r.orders.ListBuyerOrders(context.Background(), "buyer_1", 0)
	if err != nil || len(os) != 0 {
		t.Fatalf("orders = %d (%v), want none", len(os), err)
	}
	if a, b := r.domain.Stock("lst_a"), r.domain.Stock("lst_b"); a != 10 || b != 5 {
		t.Fatalf("stock a=%d b=%d, want 10 and 5", a, b)
	}
}

func TestCreateOrdersBindsEveryVoucherHoldBeforePlacement(t *testing.T) {
	r := newFulRig(t, nil, "")

	got, err := r.checkout(shopAndPlatform())
	if err != nil || len(got) != 2 {
		t.Fatalf("checkout: %v %d", err, len(got))
	}
	first := got[0]
	binds := r.promo.bindCalls()
	if len(binds) != 2 {
		t.Fatalf("binds = %v, want 2", binds)
	}
	if binds[0].GetReservationId() != first.ID || binds[0].GetOrderId() != first.ID {
		t.Fatalf("shop bind = %v, want %s bound to itself", binds[0], first.ID)
	}
	if want := "platform:" + first.CheckoutID; binds[1].GetReservationId() != want || binds[1].GetOrderId() != first.ID {
		t.Fatalf("platform bind = %v, want %s bound to %s", binds[1], want, first.ID)
	}
	if r.placer.calls != 1 || r.placer.binds != 2 {
		t.Fatalf("placement calls=%d with %d binds before it, want 1 call after both binds", r.placer.calls, r.placer.binds)
	}
}

func TestCreateOrdersWithoutVoucherMakesNoBind(t *testing.T) {
	r := newFulRig(t, nil, "")

	if _, err := r.checkout(); err != nil {
		t.Fatal(err)
	}
	if n := len(r.promo.bindCalls()); n != 0 {
		t.Fatalf("binds = %d, want 0", n)
	}
}

func TestCreateOrdersBindFailureCompensates(t *testing.T) {
	r := newFulRig(t, nil, "")
	r.promo.bindErr = errPromotionDown

	_, err := r.checkout(shopAndPlatform())
	if !errors.Is(err, order.ErrPromotionUnavailable) {
		t.Fatalf("err = %v, want ErrPromotionUnavailable", err)
	}
	r.assertUntouched(t)
	if r.placer.calls != 0 {
		t.Fatalf("PlaceOrders called %d times, want 0", r.placer.calls)
	}
	if held := r.promo.heldIDs(); len(held) != 0 {
		t.Fatalf("voucher holds left behind: %v", held)
	}
	sg, gerr := r.inner.GetSaga(context.Background(), r.sagas.lastSagaID())
	if gerr != nil || sg.Status != store.SagaStatusCompensated {
		t.Fatalf("saga = %+v %v, want COMPENSATED", sg, gerr)
	}
}

func TestCreateOrdersBindRefusedFailsCheckout(t *testing.T) {
	r := newFulRig(t, nil, "")
	r.promo.bindErr = status.Error(codes.FailedPrecondition, "hold is bound to another order")

	_, err := r.checkout(shopAndPlatform())
	if !errors.Is(err, order.ErrVoucherRejected) {
		t.Fatalf("err = %v, want ErrVoucherRejected", err)
	}
	r.assertUntouched(t)
	if held := r.promo.heldIDs(); len(held) != 0 {
		t.Fatalf("voucher holds left behind: %v", held)
	}
}

func TestCreateOrdersPlacementFailureReleasesBoundHolds(t *testing.T) {
	r := newFulRig(t, nil, "before")

	if _, err := r.checkout(shopAndPlatform()); err == nil {
		t.Fatal("placement fails, so the checkout must fail")
	}
	r.assertUntouched(t)
	if n := len(r.promo.bindCalls()); n != 2 {
		t.Fatalf("binds = %d, want both holds bound before the failure", n)
	}
	for _, b := range r.promo.bindCalls() {
		if countOf(r.promo.releases(), b.GetReservationId()) != 1 {
			t.Fatalf("hold %s not released once: %v", b.GetReservationId(), r.promo.releases())
		}
	}
}

func TestCreateOrdersAlreadyBoundHoldIsAccepted(t *testing.T) {
	r := newFulRig(t, nil, "")

	got, err := r.checkout(shopAndPlatform())
	if err != nil || len(got) != 2 {
		t.Fatalf("checkout: %v %d", err, len(got))
	}
	for _, b := range r.promo.bindCalls() {
		if b.GetReservationId() == "" || b.GetOrderId() == "" {
			t.Fatalf("incomplete bind %v", b)
		}
	}
}

func TestIdempotentReplayDoesNotBindAgain(t *testing.T) {
	r := newFulRig(t, nil, "")

	first, err := r.checkout(shopAndPlatform(), order.WithIdempotencyKey("K1"))
	if err != nil {
		t.Fatal(err)
	}
	binds := len(r.promo.bindCalls())
	second, err := r.checkout(shopAndPlatform(), order.WithIdempotencyKey("K1"))
	if err != nil || len(second) != len(first) || second[0].ID != first[0].ID {
		t.Fatalf("replay must return the same orders: %v", err)
	}
	if n := len(r.promo.bindCalls()); n != binds || binds != 2 {
		t.Fatalf("binds after replay = %d (before %d), want 2 and unchanged", n, binds)
	}
}

func resolutionErrorReleasesHolds(t *testing.T) {
	r := newFulRig(t, nil, "")
	r.promo.validErr = map[string]error{"PLAT": errPromotionDown}

	_, err := r.checkout(shopAndPlatform())
	if !errors.Is(err, order.ErrPromotionUnavailable) {
		t.Fatalf("err = %v, want ErrPromotionUnavailable", err)
	}
	r.assertUntouched(t)
	var shopHold string
	for _, c := range r.promo.reserveCalls() {
		if c.GetCode() == "SHOPA" {
			shopHold = c.GetReservationId()
		}
	}
	platformHold := "platform:" + r.sagas.lastSagaID()
	rel := r.promo.releases()
	if shopHold == "" || countOf(rel, shopHold) != 1 || countOf(rel, platformHold) != 1 {
		t.Fatalf("releases = %v, want shop hold %q and the failed platform hold %q", rel, shopHold, platformHold)
	}
}

func TestCompensationReleasesPendingReservation(t *testing.T) {
	r := newFulRig(t, func(s store.SagaRepository) store.SagaRepository { return pendingStuckSagas{s} }, "")

	_, err := r.checkout()
	if err == nil {
		t.Fatal("a reservation stuck PENDING cannot back an order: the checkout must fail")
	}
	r.assertUntouched(t)
	res, lerr := r.inner.ListReservationsBySaga(context.Background(), r.sagas.lastSagaID())
	if lerr != nil || len(res) == 0 {
		t.Fatalf("reservations: %v %d", lerr, len(res))
	}
	for _, x := range res {
		if x.Status != store.ReservationStatusReleased {
			t.Fatalf("reservation %s status = %v, want RELEASED", x.ID, x.Status)
		}
	}
	sg, _ := r.inner.GetSaga(context.Background(), r.sagas.lastSagaID())
	if sg.Status != store.SagaStatusCompensated {
		t.Fatalf("saga status = %v, want COMPENSATED", sg.Status)
	}
}

type pendingRig struct {
	domain *upstreamtest.Domain
	sagas  *fake.InMemorySagaRepository
	svc    *order.OrderService
	logs   *syncBuf
}

func newPendingRig(t *testing.T) *pendingRig {
	t.Helper()
	r := &pendingRig{
		domain: upstreamtest.NewDomain(map[string]int32{"lst_a": 10}),
		sagas:  fake.NewInMemorySagaRepository(),
		logs:   &syncBuf{},
	}
	logger := slog.New(slog.NewTextHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r.svc = newSvc(t, fake.NewInMemoryOrderRepository(), nil, nil, nil, r.domain, nil, logger,
		order.WithSagaRepository(r.sagas),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	return r
}

func (r *pendingRig) addPending(t *testing.T, id string, expires time.Time, domainKnows bool) {
	t.Helper()
	ctx := context.Background()
	sg, _, err := r.sagas.CreateSaga(ctx, store.Saga{BuyerID: "buyer_1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.sagas.CreateReservation(ctx, store.Reservation{
		ID: id, SagaID: sg.ID, SellerID: "sa", BuyerID: "buyer_1", ListingID: "lst_a", Quantity: 2,
		Status: store.ReservationStatusPending, ExpiresAt: expires,
	}); err != nil {
		t.Fatal(err)
	}
	if domainKnows {
		if _, err := r.domain.ReserveStock(ctx, &listingv1.ReserveStockRequest{ListingId: "lst_a", Quantity: 2, ReservationId: id}); err != nil {
			t.Fatal(err)
		}
	}
}

func (r *pendingRig) status(t *testing.T, id string) store.ReservationStatus {
	t.Helper()
	res, err := r.sagas.GetReservation(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return res.Status
}

func TestCompensationPendingUnknownToDomainIsNoop(t *testing.T) {
	r := newPendingRig(t)
	r.addPending(t, "res_unknown", time.Now().Add(-time.Minute), false)

	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if st := r.status(t, "res_unknown"); st != store.ReservationStatusReleased {
		t.Fatalf("status = %v, want RELEASED", st)
	}
	if strings.Contains(r.logs.String(), "release failed") {
		t.Fatalf("an unknown id must not be logged as a failure:\n%s", r.logs.String())
	}
}

func TestSweepReleasesExpiredPendingReservation(t *testing.T) {
	r := newPendingRig(t)
	r.addPending(t, "res_expired", time.Now().Add(-time.Minute), true)
	if r.domain.Stock("lst_a") != 8 {
		t.Fatalf("setup: stock = %d, want 8", r.domain.Stock("lst_a"))
	}

	if n, err := r.svc.SweepExpiredReservations(context.Background(), time.Now()); err != nil || n != 1 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	if st := r.status(t, "res_expired"); st != store.ReservationStatusReleased || r.domain.Stock("lst_a") != 10 {
		t.Fatalf("status %v stock %d, want RELEASED and 10", st, r.domain.Stock("lst_a"))
	}
	calls := r.domain.Calls.Release
	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if r.domain.Calls.Release != calls || calls != 1 {
		t.Fatalf("release calls = %d then %d, want 1 and unchanged", calls, r.domain.Calls.Release)
	}
}

func TestSweepSettleStopsAfterAFullPageOfFailingRows(t *testing.T) {
	r := newSettleRig(t)
	const page = 100
	fail := map[string]error{}
	for i := 0; i < page; i++ {
		o := r.place(t, store.OrderStatusShipped, store.CodPaymentMethod)
		if _, err := r.orders.UpdateOrderStatusFrom(context.Background(), o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); err != nil {
			t.Fatal(err)
		}
		fail[o.ID] = status.Error(codes.Internal, "promotion fails for this hold")
	}
	r.promo.cmu.Lock()
	r.promo.commitFailFor = fail
	r.promo.cmu.Unlock()

	for pass := 1; pass <= 2; pass++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		r.svc.SweepLifecycle(ctx, time.Now())
		cancel()
		if n := len(r.promo.commits()); n != pass*page {
			t.Fatalf("commits after pass %d = %d, want %d", pass, n, pass*page)
		}
	}
}
