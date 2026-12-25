package payment_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestOneAttemptPaysEveryOrderOfACheckout(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 300000)
		r.order("o2", 120000)
		a := r.start("o2", "o1", "o1")
		if a.Amount != 420000 || len(a.Items) != 2 || a.Method != store.PaymentMethodMockMoMo || a.RedirectURL != "/checkout/pay/mock/"+a.ID {
			t.Fatalf("attempt %+v, want 420000 for two orders on the mock page", a)
		}
		r.complete(a.ID, payment.MockPaid)
		r.wantAttempt(a.ID, store.AttemptSettled)
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantPayment("o2", store.PaymentStatusPaid, 1)
		r.wantUnmatched(a.ID)
	})
}

func TestStartPaymentRefusesOrdersThatCannotBePaidTogether(t *testing.T) {
	r := memoryAttemptRig(t)
	r.order("ok", 1000)
	r.order("foreign", 1000, func(o *orderv1.Order) { o.BuyerId = "buyer-2" })
	r.order("cod", 1000, func(o *orderv1.Order) { o.PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_COD })
	r.order("card", 1000, func(o *orderv1.Order) { o.PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_CARD })
	r.order("other-checkout", 1000, func(o *orderv1.Order) { o.CheckoutId = "checkout-2" })
	r.order("no-checkout-1", 1000, func(o *orderv1.Order) { o.CheckoutId = "" })
	r.order("no-checkout-2", 1000, func(o *orderv1.Order) { o.CheckoutId = "" })
	r.order("shipped", 1000, func(o *orderv1.Order) { o.Status = orderv1.OrderStatus_ORDER_STATUS_SHIPPED })
	r.order("late", 1000, func(o *orderv1.Order) { o.PaymentDueAt = timestamppb.New(r.clock.Now()) })
	many := make([]string, 0, 21)
	for i := range 21 {
		many = append(many, "m"+strconv.Itoa(i))
	}
	for name, c := range map[string]struct {
		orders []string
		want   error
	}{
		"none":                    {nil, payment.ErrOrderCount},
		"an empty id":             {[]string{""}, payment.ErrOrderCount},
		"more than twenty":        {many, payment.ErrOrderCount},
		"a foreign order":         {[]string{"ok", "foreign"}, payment.ErrNotOrderBuyer},
		"cash on delivery":        {[]string{"cod"}, payment.ErrPaymentMethodDisabled},
		"two methods":             {[]string{"ok", "card"}, payment.ErrMixedCheckout},
		"two checkouts":           {[]string{"ok", "other-checkout"}, payment.ErrMixedCheckout},
		"orders without checkout": {[]string{"no-checkout-1", "no-checkout-2"}, payment.ErrMixedCheckout},
		"a shipped order":         {[]string{"shipped"}, payment.ErrInvalidOrderState},
		"past the deadline":       {[]string{"late"}, payment.ErrPaymentDeadline},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := r.svc.StartPayment(context.Background(), c.orders, "buyer-1"); !errors.Is(err, c.want) {
				t.Fatalf("%+v, %v, want %v", got, err, c.want)
			}
		})
	}
	if _, err := r.payments.GetTransactionByOrderID(context.Background(), "ok"); !errors.Is(err, store.ErrTransactionNotFound) {
		t.Fatalf("a refused start stored a payment: %v", err)
	}
	r.start("no-checkout-1")
}

func TestARepeatedStartReturnsTheOpenAttemptAndAnotherSetReplacesIt(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 300000)
		r.order("o2", 120000)
		both := r.start("o1", "o2")
		if again := r.start("o2", "o1"); again.ID != both.ID || again.RedirectURL != both.RedirectURL {
			t.Fatalf("the same orders opened %s, want the open attempt %s", again.ID, both.ID)
		}
		one := r.start("o1")
		if one.ID == both.ID || one.Amount != 300000 {
			t.Fatalf("attempt %+v, want a new one for one order", one)
		}
		r.wantAttempt(both.ID, store.AttemptSuperseded)
		r.wantAttempt(one.ID, store.AttemptStarted)
	})
}

func TestAnAttemptEndsAtTheFirstPaymentDeadline(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 1000, func(o *orderv1.Order) { o.PaymentDueAt = timestamppb.New(r.clock.Now().Add(4 * time.Minute)) })
		short := r.start("o1", "o2")
		if want := r.clock.Now().Add(4 * time.Minute); !short.ExpiresAt.Equal(want) {
			t.Fatalf("expires at %s, want %s", short.ExpiresAt, want)
		}
		r.order("o3", 1000)
		if long := r.start("o3"); !long.ExpiresAt.Equal(r.clock.Now().Add(15 * time.Minute)) {
			t.Fatalf("expires at %s, want 15 minutes", long.ExpiresAt)
		}
		r.clock.add(4 * time.Minute)
		r.wantAttempt(short.ID, store.AttemptExpired)
	})
}

func TestAFreeOrderOpensNoPayment(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		ctx := context.Background()
		r.order("free", 0, func(o *orderv1.Order) { o.PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED })
		r.order("odd", 0)
		r.order("money", 5000)
		for _, ids := range [][]string{{"free"}, {"odd"}, {"money", "free"}} {
			if got, err := r.svc.StartPayment(ctx, ids, "buyer-1"); !errors.Is(err, payment.ErrOrderNotAwaitingPayment) {
				t.Errorf("start %v: %+v, %v, want ErrOrderNotAwaitingPayment", ids, got, err)
			}
		}
		for _, id := range []string{"free", "odd"} {
			if _, _, err := r.svc.CreatePayment(ctx, id, "buyer-1"); !errors.Is(err, payment.ErrOrderNotAwaitingPayment) {
				t.Errorf("create %s: %v, want ErrOrderNotAwaitingPayment", id, err)
			}
		}
		for _, id := range []string{"free", "odd", "money"} {
			if tx, err := r.payments.GetTransactionByOrderID(ctx, id); !errors.Is(err, store.ErrTransactionNotFound) {
				t.Errorf("%s has a payment %+v, %v, want none", id, tx, err)
			}
		}
	})
}

func TestAnAttemptAsksOnlyForTheMoney(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		withXu := func(o *orderv1.Order) { o.XuAmount = 40000 }
		r.order("started", 60000, withXu)
		r.order("created", 60000, withXu)
		if a := r.start("started"); a.Amount != 60000 {
			t.Fatalf("the attempt asks for %d, want 60000", a.Amount)
		}
		if _, _, err := r.svc.CreatePayment(context.Background(), "created", "buyer-1"); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"started", "created"} {
			tx, err := r.payments.GetTransactionByOrderID(context.Background(), id)
			if err != nil || tx.Amount != 60000 || tx.XuAmount != 40000 {
				t.Errorf("payment of %s = %+v, %v, want 60000 dong and 40000 xu", id, tx, err)
			}
		}
	})
}

func TestARefusedPaymentCanBeTriedAgain(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		first := r.start("o1")
		r.complete(first.ID, payment.MockRefused)
		r.wantAttempt(first.ID, store.AttemptFailed)
		r.wantPayment("o1", store.PaymentStatusFailed, 0)
		second := r.start("o1")
		if second.ID == first.ID {
			t.Fatal("a failed attempt was opened again")
		}
		r.complete(second.ID, payment.MockPaid)
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
	})
}

func TestTheProviderNeedsASecretOnlyWithMockData(t *testing.T) {
	if _, err := payment.NewProvider(mockSet(t), payment.MockProviderOptions{Secret: "short"}); err == nil || !strings.Contains(err.Error(), "MOCK_PROVIDER_SECRET") {
		t.Fatalf("got %v, want an error that names MOCK_PROVIDER_SECRET", err)
	}
	if p := provider(t, ""); len(p.Methods()) != 0 || p.Name() != "" {
		t.Fatalf("the provider without mock data serves %v as %q", p.Methods(), p.Name())
	}
}
