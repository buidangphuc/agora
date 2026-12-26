package payment_test

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func changed(t *testing.T, query, key, value string) string {
	t.Helper()
	v, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	v.Set(key, value)
	return v.Encode()
}

func TestAForgedCallbackChangesNothing(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 1000)
		a, other := r.start("o1"), r.start("o2")
		signed := r.complete(a.ID, payment.MockRefused)
		b := r.start("o1")
		for name, query := range map[string]string{
			"empty":               "",
			"not a query":         "%zz",
			"no signature":        changed(t, signed, "signature", ""),
			"another signature":   changed(t, signed, "signature", "00"),
			"a refusal made paid": changed(t, signed, "outcome", "paid"),
			"another attempt":     changed(t, signed, "attempt_id", b.ID),
			"another amount":      changed(t, signed, "amount", "1"),
			"a second value":      signed + "&outcome=paid",
			"an extra field":      signed + "&x=1",
		} {
			if got := r.deliver(query); got != 400 {
				t.Errorf("%s: answered %d, want 400", name, got)
			}
		}
		r.wantAttempt(b.ID, store.AttemptStarted)
		r.wantAttempt(other.ID, store.AttemptStarted)
		r.wantPayment("o1", store.PaymentStatusFailed, 0)
		r.wantPayment("o2", store.PaymentStatusPending, 0)
		if _, err := r.svc.HandleProviderCallback(context.Background(), "momo", payment.Callback{Query: signed}); !errors.Is(err, payment.ErrUnknownProvider) {
			t.Fatalf("got %v, want ErrUnknownProvider", err)
		}
	})
}

func TestARepeatedCallbackSettlesOnce(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		a := r.start("o1")
		query := r.complete(a.ID, payment.MockPaid)
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				if _, err := r.twin.HandleProviderCallback(context.Background(), payment.MockProviderName, payment.Callback{Query: query}); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantUnmatched(a.ID)
	})
}

func TestARepeatedCallbackIsAnsweredWith200AndLeavesBothOrdersPaid(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 2000)
		a := r.start("o1", "o2")
		query := r.complete(a.ID, payment.MockPaid)
		for range 2 {
			if got := r.deliver(query); got != 200 {
				t.Fatalf("answered %d, want 200", got)
			}
		}
		r.wantAttempt(a.ID, store.AttemptSettled)
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantPayment("o2", store.PaymentStatusPaid, 1)
	})
}

func TestParallelFirstCallbacksAndTheStatusCheckSettleOnce(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 2000)
		a := r.start("o1", "o2")
		query := r.complete(a.ID, payment.MockCallbackLost)
		r.wantPayment("o1", store.PaymentStatusPending, 0)
		r.clock.add(6 * time.Minute)
		var wg sync.WaitGroup
		for i := range 10 {
			svc := r.svc
			if i%2 == 1 {
				svc = r.twin
			}
			wg.Go(func() {
				if _, err := svc.HandleProviderCallback(context.Background(), payment.MockProviderName, payment.Callback{Query: query}); err != nil {
					t.Error(err)
				}
			})
			wg.Go(func() {
				if err := svc.SweepPayments(context.Background()); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantPayment("o2", store.PaymentStatusPaid, 1)
		r.wantUnmatched(a.ID)
	})
}

func TestAWrongAmountSettlesNothing(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		a := r.start("o1")
		r.complete(a.ID, payment.MockWrongAmount)
		r.wantPayment("o1", store.PaymentStatusPending, 0)
		r.wantUnmatched(a.ID, looseMoney{store.UnmatchedWrongAmount, 1001})
		r.complete(a.ID, payment.MockPaid)
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
	})
}

func TestASecondPaymentOfOneAttemptIsKeptAsUnmatchedMoney(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 500)
		a := r.start("o1", "o2")
		r.complete(a.ID, payment.MockPaid)
		r.complete(a.ID, payment.MockPaid)
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantUnmatched(a.ID, looseMoney{store.UnmatchedDuplicatePayment, 1500})
	})
}

func TestMoneyForACancelledOrderIsKeptApartFromTheOtherOrder(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		r.order("o2", 700)
		a := r.start("o1", "o2")
		r.orders.orders["o2"].Status = orderv1.OrderStatus_ORDER_STATUS_CANCELLED
		r.complete(a.ID, payment.MockPaid)
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantPayment("o2", store.PaymentStatusCancelled, 0)
		r.wantUnmatched(a.ID, looseMoney{store.UnmatchedOrderCancelled, 700})
		r.wantAttempt(a.ID, store.AttemptSettled)
	})
}

func TestMoneyWaitsWhileTheOrderServiceIsDown(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		a := r.start("o1")
		r.orders.err = status.Error(codes.Unavailable, "down")
		query := r.complete(a.ID, payment.MockPaid)
		if got := r.deliver(query); got != 200 {
			t.Fatalf("answered %d, want 200: the money is recorded", got)
		}
		r.wantPayment("o1", store.PaymentStatusPending, 0)
		if got, err := r.svc.GetPaymentAttempt(context.Background(), a.ID); err != nil || !got.Confirming {
			t.Fatalf("%+v, %v, want an attempt that is being confirmed", got, err)
		}
		r.clock.add(2 * time.Minute)
		if err := r.svc.SweepPayments(context.Background()); err == nil {
			t.Fatal("a sweep that cannot read the order reported success")
		}
		r.orders.err = nil
		started, err := r.svc.StartPayment(context.Background(), []string{"o1"}, "buyer-1")
		if err != nil || started.Attempt.ID != a.ID || started.RedirectURL != "" {
			t.Fatalf("%+v, %v, want the paid attempt without a page to pay again", started, err)
		}
		r.clock.add(2 * time.Minute)
		r.sweep()
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
		r.wantUnmatched(a.ID)
	})
}

func TestALostCallbackIsFoundByTheStatusCheck(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		a := r.start("o1")
		r.complete(a.ID, payment.MockCallbackLost)
		r.clock.add(4 * time.Minute)
		r.sweep()
		r.wantPayment("o1", store.PaymentStatusPending, 0)
		r.clock.add(2 * time.Minute)
		r.sweep()
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
	})
}

func TestLateMoneyStillPaysAnOpenOrder(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("expired", 1000)
		a := r.start("expired")
		r.clock.add(31 * time.Minute)
		r.sweep()
		stored, err := r.attempts.GetAttempt(context.Background(), a.ID)
		if err != nil || stored.Status != store.AttemptExpired {
			t.Fatalf("%+v, %v, want EXPIRED", stored, err)
		}
		r.complete(a.ID, payment.MockPaid)
		r.wantPayment("expired", store.PaymentStatusPaid, 1)

		r.order("replaced", 1000)
		r.order("more", 500)
		old := r.start("replaced")
		current := r.start("replaced", "more")
		r.complete(old.ID, payment.MockPaid)
		r.wantPayment("replaced", store.PaymentStatusPaid, 1)
		r.complete(current.ID, payment.MockPaid)
		r.wantPayment("replaced", store.PaymentStatusPaid, 1)
		r.wantPayment("more", store.PaymentStatusPaid, 1)
		r.wantUnmatched(current.ID, looseMoney{store.UnmatchedAlreadyPaid, 1000})
	})
}

func TestARefusalAfterTheMoneyChangesNothing(t *testing.T) {
	eachAttemptBackend(t, func(t *testing.T, r *attemptRig) {
		r.order("o1", 1000)
		a := r.start("o1")
		r.orders.err = status.Error(codes.Unavailable, "down")
		r.complete(a.ID, payment.MockPaid)
		r.complete(a.ID, payment.MockRefused)
		r.orders.err = nil
		r.wantPayment("o1", store.PaymentStatusPending, 0)
		r.clock.add(2 * time.Minute)
		r.sweep()
		r.wantPayment("o1", store.PaymentStatusPaid, 1)
	})
}

type silentProvider struct {
	payment.Provider
	silentFor string
	paid      map[string]int64
}

func (p *silentProvider) Query(_ context.Context, a store.Attempt) ([]payment.ProviderResult, error) {
	if a.ID == p.silentFor {
		return nil, errors.New("timeout")
	}
	if amount := p.paid[a.ID]; amount > 0 {
		return []payment.ProviderResult{{AttemptID: a.ID, ProviderTxnID: "T-" + a.ID, Amount: amount, Paid: true}}, nil
	}
	return nil, nil
}

func TestAFailedStatusCheckStopsNothingElse(t *testing.T) {
	r := memoryAttemptRig(t)
	p := &silentProvider{Provider: fixtureProvider(), paid: map[string]int64{}}
	r.svc = newSvc(r.payments, nil, r.orders, nil, withAttempts(r.attempts), withOptions(payment.WithProvider(p), payment.WithClock(r.clock.Now)))
	r.order("silent", 1000)
	r.order("answered", 1000)
	silent, answered := r.start("silent"), r.start("answered")
	p.silentFor, p.paid[answered.ID] = silent.ID, 1000
	r.clock.add(31 * time.Minute)
	if err := r.svc.SweepPayments(context.Background()); err == nil {
		t.Fatal("the failed check was not reported")
	}
	r.wantPayment("answered", store.PaymentStatusPaid, 1)
	if a, err := r.attempts.GetAttempt(context.Background(), silent.ID); err != nil || a.Status != store.AttemptStarted {
		t.Fatalf("%+v, %v, want the attempt without an answer still open", a, err)
	}
	p.silentFor = ""
	r.clock.add(6 * time.Minute)
	r.sweep()
	if a, err := r.attempts.GetAttempt(context.Background(), silent.ID); err != nil || a.Status != store.AttemptExpired {
		t.Fatalf("%+v, %v, want EXPIRED after the last answer", a, err)
	}
}
