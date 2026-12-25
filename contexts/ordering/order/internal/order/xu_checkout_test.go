package order_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type xuBank struct {
	mu       sync.Mutex
	balance  int64
	held     map[string]int64
	checkout map[string]string
	bound    map[string]bool
	refuse   map[string]error
	lose     map[string]error
	calls    []string
}

func newXuBank(balance int64) *xuBank {
	return &xuBank{balance: balance, held: map[string]int64{}, checkout: map[string]string{}, bound: map[string]bool{}, refuse: map[string]error{}, lose: map[string]error{}}
}

func (b *xuBank) call(name string, apply func() error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, name)
	if err := b.refuse[name]; err != nil {
		return err
	}
	if err := apply(); err != nil {
		return err
	}
	return b.lose[name]
}

func (b *xuBank) called(name string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, c := range b.calls {
		if c == name {
			n++
		}
	}
	return n
}

func (b *xuBank) left() (balance int64, open int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.balance, len(b.held)
}

func (b *xuBank) heal() {
	b.mu.Lock()
	defer b.mu.Unlock()
	clear(b.refuse)
	clear(b.lose)
	b.calls = nil
}

func xuShortStatus() error {
	st, _ := status.New(codes.FailedPrecondition, "not enough xu").WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: "XU_SHORT"})
	return st.Err()
}

func (b *xuBank) GetXuBalance(_ context.Context, _ *promotionv1.GetXuBalanceRequest, _ ...grpc.CallOption) (*promotionv1.GetXuBalanceResponse, error) {
	resp := &promotionv1.GetXuBalanceResponse{}
	return resp, b.call("balance", func() error { resp.BalanceXu = b.balance; return nil })
}

func (b *xuBank) HoldXu(_ context.Context, in *promotionv1.HoldXuRequest, _ ...grpc.CallOption) (*promotionv1.HoldXuResponse, error) {
	return &promotionv1.HoldXuResponse{}, b.call("hold", func() error {
		var total int64
		for _, s := range in.GetShares() {
			total += s.GetAmountXu()
		}
		if total > b.balance {
			return xuShortStatus()
		}
		b.balance -= total
		for _, s := range in.GetShares() {
			if s.GetAmountXu() > 0 {
				b.held[s.GetOrderId()], b.checkout[s.GetOrderId()] = s.GetAmountXu(), in.GetCheckoutId()
			}
		}
		return nil
	})
}

func (b *xuBank) BindXu(_ context.Context, in *promotionv1.BindXuRequest, _ ...grpc.CallOption) (*promotionv1.BindXuResponse, error) {
	return &promotionv1.BindXuResponse{}, b.call("bind", func() error { b.bound[in.GetCheckoutId()] = true; return nil })
}

func (b *xuBank) ReturnXu(_ context.Context, in *promotionv1.ReturnXuRequest, _ ...grpc.CallOption) (*promotionv1.ReturnXuResponse, error) {
	resp := &promotionv1.ReturnXuResponse{}
	return resp, b.call("return", func() error {
		give := min(in.GetAmountXu(), b.held[in.GetOrderId()])
		b.held[in.GetOrderId()] -= give
		b.balance += give
		resp.ReturnedXu = give
		return nil
	})
}

func (b *xuBank) ReleaseXu(_ context.Context, in *promotionv1.ReleaseXuRequest, _ ...grpc.CallOption) (*promotionv1.ReleaseXuResponse, error) {
	return &promotionv1.ReleaseXuResponse{}, b.call("release", func() error {
		for id, amount := range b.held {
			if id == in.GetOrderId() || (in.GetCheckoutId() != "" && b.checkout[id] == in.GetCheckoutId()) {
				b.balance += amount
				delete(b.held, id)
			}
		}
		return nil
	})
}

func xuTotal(orders []store.Order) (xu, money int64) {
	for _, o := range orders {
		xu += o.XuAmount
		money += o.TotalAmount
	}
	return xu, money
}

const twoSellerTotal = 44000

func TestACheckoutHoldsAndBindsXuBeforeItPlaces(t *testing.T) {
	bank := newXuBank(50000)
	r := twoSellerRig(t, 5, order.WithXuClient(bank))
	want := int64(twoSellerTotal - 10001)
	placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(10001, &want))
	if err != nil || len(placed) != 2 {
		t.Fatalf("placed %d orders, err=%v", len(placed), err)
	}
	if xu, money := xuTotal(placed); xu != 10001 || money != want {
		t.Errorf("the orders carry %d xu and %d dong, want 10001 and %d", xu, money, want)
	}
	for _, o := range placed {
		if o.ItemsSubtotal+o.ShippingFee-o.DiscountAmount-o.XuAmount != o.TotalAmount {
			t.Errorf("%s does not add up: %+v", o.SellerID, o)
		}
		if bank.held[o.ID] != o.XuAmount {
			t.Errorf("%s holds %d xu, want its %d", o.SellerID, bank.held[o.ID], o.XuAmount)
		}
	}
	if balance, _ := bank.left(); balance != 50000-10001 || !bank.bound[placed[0].CheckoutID] {
		t.Errorf("balance %d, bound %v", balance, bank.bound)
	}
	if !slices.Equal(bank.calls, []string{"hold", "bind"}) {
		t.Errorf("calls = %v, want one hold and one bind", bank.calls)
	}
}

func TestXuCanCoverAWholeCheckout(t *testing.T) {
	bank := newXuBank(twoSellerTotal)
	r := twoSellerRig(t, 5, order.WithXuClient(bank))
	placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(twoSellerTotal, nil))
	if err != nil {
		t.Fatal(err)
	}
	if xu, money := xuTotal(placed); xu != twoSellerTotal || money != 0 {
		t.Errorf("the orders carry %d xu and %d dong, want %d and 0", xu, money, twoSellerTotal)
	}
}

func TestACheckoutWithoutXuMakesNoXuCall(t *testing.T) {
	bank := newXuBank(50000)
	r := twoSellerRig(t, 5, order.WithXuClient(bank))
	placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.CancelOrder(context.Background(), placed[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(bank.calls) != 0 {
		t.Errorf("calls = %v, want none", bank.calls)
	}
}

type refusingPlacer struct{ err error }

func (p refusingPlacer) PlaceOrders(context.Context, string, []store.PlacedOrder) ([]store.Order, error) {
	return nil, p.err
}

func TestAFailedCheckoutGivesItsXuBack(t *testing.T) {
	down := status.Error(codes.Unavailable, "promotion down")
	ended := status.Error(codes.FailedPrecondition, "xu hold ended")
	for name, tc := range map[string]struct {
		refuse, lose string
		err          error
		placer       error
		want         error
	}{
		"hold refused":             {refuse: "hold", err: down, want: order.ErrPromotionUnavailable},
		"answer to the hold lost":  {lose: "hold", err: down, want: order.ErrPromotionUnavailable},
		"bind refused":             {refuse: "bind", err: down, want: order.ErrPromotionUnavailable},
		"answer to the bind lost":  {lose: "bind", err: down, want: order.ErrPromotionUnavailable},
		"hold ended before a bind": {refuse: "bind", err: ended, want: order.ErrXuAmountChanged},
		"placement refused":        {placer: store.ErrReservationLost, want: order.ErrReservationLost},
		"placement failed":         {placer: errors.New("database gone"), want: nil},
	} {
		t.Run(name, func(t *testing.T) {
			bank := newXuBank(50000)
			bank.refuse[tc.refuse], bank.lose[tc.lose] = tc.err, tc.err
			opts := []order.OrderServiceOption{order.WithXuClient(bank)}
			if tc.placer != nil {
				opts = append(opts, order.WithOrderPlacer(refusingPlacer{tc.placer}))
			}
			r := twoSellerRig(t, 5, opts...)
			_, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(1000, nil))
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if balance, open := bank.left(); balance != 50000 || open != 0 {
				t.Errorf("balance %d with %d holds, want 50000 and 0", balance, open)
			}
			if n := len(r.buyerOrders(t)); n != 0 {
				t.Errorf("%d orders exist, want 0", n)
			}
			sg, err := r.sagas.GetSaga(context.Background(), r.sagas.lastSagaID())
			if err != nil || sg.XuHeld || sg.Status != store.SagaStatusCompensated {
				t.Errorf("saga = %+v, err=%v, want it compensated and holding no xu", sg, err)
			}
		})
	}
}

type blindOrders struct{ *fake.InMemoryOrderRepository }

func (blindOrders) GetOrder(context.Context, string) (store.Order, error) {
	return store.Order{}, errors.New("database gone")
}

func TestAnUnknownPlacementReleasesNoXu(t *testing.T) {
	bank := newXuBank(50000)
	sagas := &recordingSagaRepo{SagaRepository: fake.NewInMemorySagaRepository()}
	base := twoSellerRig(t, 5)
	blind := blindOrders{fake.NewInMemoryOrderRepository()}
	blind.SetMoneyPurchase("buyer_1", true)
	svc := newSvc(t, blind, base.cart, nil, nil, base.domain, nil, nil,
		order.WithSagaRepository(sagas), order.WithXuClient(bank), order.WithOrderPlacer(refusingPlacer{errors.New("commit answer lost")}))
	_, err := svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(1000, nil))
	if !errors.Is(err, order.ErrPlacementUnknown) {
		t.Fatalf("err = %v, want ErrPlacementUnknown", err)
	}
	if n := bank.called("release"); n != 0 {
		t.Errorf("%d releases, want none while the orders may exist", n)
	}
	if sg, err := sagas.GetSaga(context.Background(), sagas.lastSagaID()); err != nil || !sg.XuHeld || sg.Status != store.SagaStatusPending {
		t.Errorf("saga = %+v, err=%v, want it pending with its xu", sg, err)
	}
}

func TestTheStaleSagaSweepReturnsXu(t *testing.T) {
	bank := newXuBank(50000)
	r := twoSellerRig(t, 5, order.WithXuClient(bank), order.WithOrderPlacer(refusingPlacer{store.ErrReservationLost}),
		order.WithReservationTTL(time.Minute), order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	bank.refuse["release"] = status.Error(codes.Unavailable, "promotion down")
	for i, key := range []string{"k1", "k1", "k3"} {
		if _, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(1000, nil), order.WithIdempotencyKey(key)); !errors.Is(err, order.ErrReservationLost) {
			t.Fatalf("checkout %d: %v, want ErrReservationLost: a failed checkout frees its key", i, err)
		}
	}
	sweep := func() map[store.SagaStatus]int {
		t.Helper()
		if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		got := map[store.SagaStatus]int{}
		for _, id := range r.sagas.sagaIDs() {
			sg, err := r.sagas.GetSaga(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			got[sg.Status]++
		}
		return got
	}
	before := bank.called("release")
	if got := sweep(); got[store.SagaStatusPending] != 3 {
		t.Errorf("while promotion is down: %v, want 3 pending sagas", got)
	}
	if n := bank.called("release") - before; n != 1 {
		t.Errorf("a tick made %d calls while promotion is down, want 1", n)
	}
	bank.heal()
	if got := sweep(); got[store.SagaStatusCompensated] != 3 {
		t.Errorf("after promotion came back: %v, want 3 compensated sagas", got)
	}
	if balance, open := bank.left(); balance != 50000 || open != 0 {
		t.Errorf("balance %d with %d holds, want 50000 and 0", balance, open)
	}
}

func TestXuAmountsThatDoNotFitAreRefused(t *testing.T) {
	shown := int64(twoSellerTotal - 999)
	for name, tc := range map[string]struct {
		amount   int64
		expected *int64
		want     error
		calls    []string
	}{
		"more than the balance":    {5001, nil, order.ErrXuShort, []string{"hold", "release"}},
		"more than the orders":     {twoSellerTotal + 1, nil, order.ErrXuAmountChanged, nil},
		"another total than shown": {1000, &shown, order.ErrXuAmountChanged, nil},
		"another total without xu": {0, &shown, order.ErrXuAmountChanged, nil},
	} {
		t.Run(name, func(t *testing.T) {
			bank := newXuBank(5000)
			r := twoSellerRig(t, 5, order.WithXuClient(bank))
			_, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(tc.amount, tc.expected))
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if balance, open := bank.left(); balance != 5000 || open != 0 || !slices.Equal(bank.calls, tc.calls) {
				t.Errorf("balance %d, %d holds, calls %v, want 5000, 0 and %v", balance, open, bank.calls, tc.calls)
			}
			if a, b := r.domain.Stock("lst_a"), r.domain.Stock("lst_b"); a != 10 || b != 5 {
				t.Errorf("stock = %d and %d, want 10 and 5", a, b)
			}
		})
	}
}

func TestARepeatedCheckoutTakesXuOnce(t *testing.T) {
	bank := newXuBank(5000)
	r := twoSellerRig(t, 5, order.WithXuClient(bank))
	var ids [2][]string
	for i := range ids {
		placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithXu(3000, nil), order.WithIdempotencyKey("key-1"))
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range placed {
			ids[i] = append(ids[i], o.ID)
		}
		slices.Sort(ids[i])
	}
	if !slices.Equal(ids[0], ids[1]) || bank.called("hold") != 1 {
		t.Errorf("orders %v and %v with %d holds, want the same orders and one hold", ids[0], ids[1], bank.called("hold"))
	}
}

func TestThePreviewShowsXuAndHoldsNone(t *testing.T) {
	bank := newXuBank(5000)
	r := pvNew(t, pvOpts{addrs: []*identityv1.Address{pvHome()}, xu: bank})
	preview := func(amount int64) (available bool, balance, usable, xu, money int64) {
		t.Helper()
		got, err := r.svc.PreviewCheckout(context.Background(), "buyer_1", "", []string{"ci_a"}, order.WithXu(amount, nil))
		if err != nil {
			t.Fatal(err)
		}
		var shares int64
		for _, g := range got.GetGroups() {
			shares += g.GetXuAmount()
		}
		if shares != got.GetXuAmount() {
			t.Errorf("the groups carry %d xu, the preview %d", shares, got.GetXuAmount())
		}
		return got.GetXuAvailable(), got.GetXuBalance(), got.GetXuUsable(), got.GetXuAmount(), got.GetTotalAmount()
	}
	if ok, balance, usable, xu, money := preview(9000); !ok || balance != 5000 || usable != 5000 || xu != 5000 || money != 17000 {
		t.Errorf("preview = %v %d %d %d %d, want 5000 of 5000 xu and 17000 dong", ok, balance, usable, xu, money)
	}
	if ok, _, usable, xu, money := preview(0); !ok || usable != 5000 || xu != 0 || money != 22000 {
		t.Errorf("preview without xu = %v %d %d %d, want 5000 usable and 22000 dong", ok, usable, xu, money)
	}
	bank.balance = 90000
	if _, balance, usable, _, _ := preview(0); balance != 90000 || usable != 22000 {
		t.Errorf("balance %d and usable %d, want 90000 and the 22000 the order costs", balance, usable)
	}
	bank.refuse["balance"] = status.Error(codes.Unavailable, "promotion down")
	if ok, balance, usable, xu, money := preview(9000); ok || balance != 0 || usable != 0 || xu != 0 || money != 22000 {
		t.Errorf("preview without promotion = %v %d %d %d %d, want no xu and 22000 dong", ok, balance, usable, xu, money)
	}
	if n := bank.called("hold"); n != 0 {
		t.Errorf("the preview made %d holds", n)
	}
}
