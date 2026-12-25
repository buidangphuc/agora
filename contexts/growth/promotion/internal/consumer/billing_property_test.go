package consumer_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription/paymentfake"
)

type unreliableWallet struct {
	*paymentfake.Charger
	down, empty, losesReply bool
}

func (w *unreliableWallet) ChargeSellerFee(ctx context.Context, sellerID string, amount int64, referenceID string) (bool, error) {
	if w.down {
		return false, status.Error(codes.Unavailable, "down")
	}
	if booked, err := w.Charger.SellerFeeBooked(ctx, sellerID, referenceID); err != nil || (w.empty && !booked) {
		return false, status.Error(codes.FailedPrecondition, "insufficient balance")
	}
	created, err := w.Charger.ChargeSellerFee(ctx, sellerID, amount, referenceID)
	if err == nil && w.losesReply {
		w.losesReply = false
		return false, status.Error(codes.Unavailable, "reply lost")
	}
	return created, err
}

func (w *unreliableWallet) SellerFeeBooked(ctx context.Context, sellerID, referenceID string) (bool, error) {
	if w.down {
		return false, status.Error(codes.Unavailable, "down")
	}
	return w.Charger.SellerFeeBooked(ctx, sellerID, referenceID)
}

type term struct {
	seq  int64
	plan string
}

type termRecorder struct {
	*storefake.InMemorySubscriptionRepository
	now    time.Time
	prices map[string]int64
	terms  []term
}

func (r *termRecorder) GetPlanByID(ctx context.Context, id string) (store.Plan, error) {
	p, err := r.InMemorySubscriptionRepository.GetPlanByID(ctx, id)
	if price, ok := r.prices[id]; ok {
		p.Price = price
	}
	return p, err
}

func (r *termRecorder) WithSellerLock(ctx context.Context, sellerID string, fn func(context.Context, store.SubscriptionTx) error) error {
	recording := &recordingTx{now: r.now}
	err := r.InMemorySubscriptionRepository.WithSellerLock(ctx, sellerID, func(ctx context.Context, tx store.SubscriptionTx) error {
		recording.SubscriptionTx = tx
		return fn(ctx, recording)
	})
	if err == nil {
		r.terms = append(r.terms, recording.started...)
	}
	return err
}

type recordingTx struct {
	store.SubscriptionTx
	now     time.Time
	started []term
}

func (t *recordingTx) UpdatePeriod(ctx context.Context, p store.SubscriptionPeriod) (store.SellerSubscription, error) {
	cur, err := t.Get(ctx)
	if err != nil {
		return store.SellerSubscription{}, err
	}
	if p.PeriodSeq != cur.PeriodSeq {
		p.CurrentPeriodStart, p.CurrentPeriodEnd = t.now, t.now.Add(p.CurrentPeriodEnd.Sub(p.CurrentPeriodStart))
		t.started = append(t.started, term{p.PeriodSeq, p.PlanID})
	}
	return t.SubscriptionTx.UpdatePeriod(ctx, p)
}

func limitRapid(t *testing.T, checks, steps int) {
	t.Helper()
	for name, value := range map[string]int{"rapid.checks": checks, "rapid.steps": steps} {
		old := flag.Lookup(name).Value.String()
		if err := flag.Set(name, strconv.Itoa(value)); err != nil {
			t.Fatalf("set %s: %v", name, err)
		}
		t.Cleanup(func() { _ = flag.Set(name, old) })
	}
}

func bookedTerm(t *rapid.T, fee paymentfake.Call) term {
	t.Helper()
	var out term
	parts := strings.Split(fee.ReferenceID, ":")
	if len(parts) != 4 {
		t.Fatalf("reference = %q", fee.ReferenceID)
	}
	if _, err := fmt.Sscan(parts[2], &out.seq); err != nil {
		t.Fatalf("reference = %q: %v", fee.ReferenceID, err)
	}
	out.plan = parts[3]
	return out
}

func TestEveryPeriodIsPaidOnceAndEveryFeeGivesATerm(t *testing.T) {
	const seller = "seller-1"
	paidPlans := []string{"plan_pro", "plan_premium"}
	limitRapid(t, 1000, 40)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		repo := &termRecorder{InMemorySubscriptionRepository: storefake.NewInMemorySubscriptionRepository(), now: renewT0, prices: map[string]int64{}}
		wallet := &unreliableWallet{Charger: paymentfake.New()}
		svc := subscription.New(repo, quiet).WithPayment(wallet)
		sweeper := consumer.NewRenewalSweeper(repo, wallet, consumer.RenewalConfig{RetryWindow: retryWindow, Logger: quiet, Now: func() time.Time { return repo.now }})
		sweep := func(t *rapid.T) {
			if _, err := sweeper.Sweep(ctx); err != nil {
				t.Fatalf("Sweep: %v", err)
			}
		}
		read := func(t *rapid.T) (out store.SellerSubscription) {
			err := repo.InMemorySubscriptionRepository.WithSellerLock(ctx, seller, func(ctx context.Context, tx store.SubscriptionTx) (err error) {
				out, err = tx.Get(ctx)
				return err
			})
			if err != nil {
				t.Fatalf("read subscription: %v", err)
			}
			return out
		}
		fees := func(t *rapid.T) map[int64]string {
			out := map[int64]string{}
			for _, f := range wallet.Fees() {
				b := bookedTerm(t, f)
				if other, ok := out[b.seq]; ok {
					t.Fatalf("period %d was charged for %s and for %s", b.seq, other, b.plan)
				}
				out[b.seq] = b.plan
			}
			return out
		}
		var lastSeq int64

		t.Repeat(map[string]func(*rapid.T){
			"subscribe": func(t *rapid.T) {
				_, _ = svc.Subscribe(ctx, seller, rapid.SampledFrom(append([]string{store.FreePlan().ID}, paidPlans...)).Draw(t, "plan"))
			},
			"cancel": func(*rapid.T) { _, _ = svc.Cancel(ctx, seller) },
			"sweep":  sweep,
			"wait": func(t *rapid.T) {
				repo.now = repo.now.Add(rapid.SampledFrom([]time.Duration{time.Minute, retryWindow, 30 * renewDay}).Draw(t, "for"))
			},
			"payment changes": func(t *rapid.T) {
				wallet.down = rapid.Bool().Draw(t, "down")
				wallet.empty = rapid.Bool().Draw(t, "empty")
			},
			"next reply is lost": func(*rapid.T) { wallet.losesReply = true },
			"price changes": func(t *rapid.T) {
				repo.prices[rapid.SampledFrom(paidPlans).Draw(t, "plan")] = rapid.Int64Range(1, 9).Draw(t, "price") * 100000
			},
			"": func(t *rapid.T) {
				booked, stored := fees(t), read(t)
				if stored.PeriodSeq < lastSeq {
					t.Fatalf("period_seq fell from %d to %d", lastSeq, stored.PeriodSeq)
				}
				lastSeq = stored.PeriodSeq
				if stored.Status == store.SubscriptionStatusActive && booked[stored.PeriodSeq] != stored.PlanID {
					t.Fatalf("ACTIVE %s in period %d, but the fee of that period is for %q", stored.PlanID, stored.PeriodSeq, booked[stored.PeriodSeq])
				}
			},
		})

		wallet.down, wallet.empty, wallet.losesReply = false, false, false
		sweep(t)
		if _, err := svc.Subscribe(ctx, seller, "plan_pro"); err != nil {
			t.Fatalf("Subscribe with a healthy payment: %v", err)
		}
		booked := fees(t)
		if len(repo.terms) != len(booked) {
			t.Fatalf("terms %v do not match the fees %v", repo.terms, booked)
		}
		for _, started := range repo.terms {
			if booked[started.seq] != started.plan {
				t.Fatalf("term %d started on %s, its fee is for %q", started.seq, started.plan, booked[started.seq])
			}
		}
	})
}
