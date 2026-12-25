package voucher_test

import (
	"context"
	"flag"
	"fmt"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/voucher"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const holdLifetime = 15 * time.Minute

var holdsT0 = time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC)

type modelHold struct {
	buyer    string
	discount int64
	expires  time.Time
	order    string
	state    string
}

type holdsModel struct {
	quota, perUser int64
	now            time.Time
	holds          map[string]*modelHold
}

func (m *holdsModel) live(h *modelHold) bool {
	return h.state == "held" && (h.order != "" || m.now.Before(h.expires))
}

func (m *holdsModel) count(match func(*modelHold) bool) int64 {
	var n int64
	for _, h := range m.holds {
		if match(h) {
			n++
		}
	}
	return n
}

func (m *holdsModel) committed() int64 {
	return m.count(func(h *modelHold) bool { return h.state == "committed" })
}

func (m *holdsModel) liveHolds() int64 { return m.count(m.live) }

func (m *holdsModel) ofBuyer(buyer string) int64 {
	return m.count(func(h *modelHold) bool { return h.buyer == buyer && (h.state == "committed" || m.live(h)) })
}

func (m *holdsModel) reserve(id, buyer string, discount int64) (valid bool, refusal promotionv1.VoucherRefusal, amount int64) {
	if h, ok := m.holds[id]; ok {
		return h.state != "released", promotionv1.VoucherRefusal_VOUCHER_REFUSAL_RESERVATION_RELEASED, h.discount
	}
	if m.perUser > 0 && m.ofBuyer(buyer) >= m.perUser {
		return false, promotionv1.VoucherRefusal_VOUCHER_REFUSAL_PER_USER_LIMIT, 0
	}
	if m.quota > 0 && m.committed()+m.liveHolds() >= m.quota {
		return false, promotionv1.VoucherRefusal_VOUCHER_REFUSAL_QUOTA_EXHAUSTED, 0
	}
	m.holds[id] = &modelHold{buyer: buyer, discount: discount, expires: m.now.Add(holdLifetime), state: "held"}
	return true, 0, discount
}

func (m *holdsModel) commit(id string) bool {
	h, ok := m.holds[id]
	if ok && m.live(h) {
		h.state = "committed"
	}
	return ok && h.state == "committed"
}

func (m *holdsModel) release(id string) bool {
	h, ok := m.holds[id]
	if ok && h.state == "held" {
		h.state = "released"
	}
	return ok && h.state == "released"
}

func (m *holdsModel) bind(id, order string) bool {
	h, ok := m.holds[id]
	if ok && h.order == "" && m.live(h) {
		h.order = order
	}
	return ok && h.order == order && h.state != "released"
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

func checkHolds(t *testing.T, svc *voucher.Service, vouchers store.VoucherRepository, reservations store.ReservationRepository) {
	t.Helper()
	run := 0
	rapid.Check(t, func(t *rapid.T) {
		run++
		ctx := context.Background()
		m := &holdsModel{
			quota:   rapid.SampledFrom([]int64{0, 1, 1, 2}).Draw(t, "quota"),
			perUser: rapid.Int64Range(0, 2).Draw(t, "per_user_limit"),
			now:     holdsT0,
			holds:   map[string]*modelHold{},
		}
		svc.SetClock(func() time.Time { return m.now })
		code := fmt.Sprintf("HOLDS%d", run)
		v, err := vouchers.Create(ctx, store.Voucher{
			Code: code, Scope: 2, DiscountType: 1, DiscountValue: 10, Quota: m.quota, PerUserLimit: int32(m.perUser),
			Kind: store.VoucherKindStandard, Active: true, StartsAt: holdsT0.Add(-time.Hour), EndsAt: holdsT0.AddDate(10, 0, 0),
		}, func(v store.Voucher) (outbox.Row, error) {
			return outbox.Row{EventID: "ev-" + v.ID, AggregateType: "voucher", AggregateID: v.ID, EventType: "platform.promotion.v1.VoucherChanged", Payload: []byte("x"), Topic: "promotion.events"}, nil
		})
		if err != nil {
			t.Fatalf("create voucher: %v", err)
		}
		buyers := []string{"ann", "ben", "cat"}
		holdID := func(n int) string { return fmt.Sprintf("%s-r%d", code, n) }
		knownOrNext := func(t *rapid.T) string {
			return holdID(rapid.IntRange(1, len(m.holds)+1).Draw(t, "hold"))
		}

		reserve := func(t *rapid.T, id string) {
			buyer := rapid.SampledFrom(buyers).Draw(t, "buyer")
			subtotal := rapid.Int64Range(1, 50).Draw(t, "subtotal") * 1000
			got, err := svc.ValidateAndReserve(ctx, id, code, buyer, subtotal, "")
			if err != nil {
				t.Fatalf("reserve %s: %v", id, err)
			}
			valid, refusal, amount := m.reserve(id, buyer, subtotal/10)
			if got.Valid != valid || (valid && got.DiscountAmount != amount) || (!valid && got.Refusal != refusal) {
				t.Fatalf("reserve %s for %s = %+v, want valid=%v refusal=%s discount=%d", id, buyer, got, valid, refusal, amount)
			}
		}
		bind := func(t *rapid.T, id, order string) {
			got, err := svc.BindReservation(ctx, id, order)
			if want := m.bind(id, order); got != want || (err == nil) != want {
				t.Fatalf("bind %s to %s = %v, %v; want %v", id, order, got, err, want)
			}
		}

		t.Repeat(map[string]func(*rapid.T){
			"reserve":       func(t *rapid.T) { reserve(t, holdID(len(m.holds)+1)) },
			"reserve again": func(t *rapid.T) { reserve(t, knownOrNext(t)) },
			"reserve and bind": func(t *rapid.T) {
				id := holdID(len(m.holds) + 1)
				reserve(t, id)
				bind(t, id, id+"-order")
			},
			"commit": func(t *rapid.T) {
				id := knownOrNext(t)
				got, err := svc.CommitReservation(ctx, id)
				if want := m.commit(id); err != nil || got != want {
					t.Fatalf("commit %s = %v, %v; want %v", id, got, err, want)
				}
			},
			"release": func(t *rapid.T) {
				id := knownOrNext(t)
				got, err := svc.ReleaseReservation(ctx, id)
				if want := m.release(id); err != nil || got != want {
					t.Fatalf("release %s = %v, %v; want %v", id, got, err, want)
				}
			},
			"bind": func(t *rapid.T) {
				id := knownOrNext(t)
				bind(t, id, id+rapid.SampledFrom([]string{"-order", "-other"}).Draw(t, "order"))
			},
			"wait": func(t *rapid.T) {
				m.now = m.now.Add(rapid.SampledFrom([]time.Duration{time.Minute, holdLifetime - time.Second, holdLifetime}).Draw(t, "for"))
			},
			"raise quota": func(t *rapid.T) {
				if m.quota == 0 || m.quota == 4 {
					t.SkipNow()
				}
				m.quota++
				if _, err := svc.UpdateVoucher(ctx, voucher.UpdateVoucherParams{VoucherID: v.ID, Quota: &m.quota, AuditActorID: "admin-1"}); err != nil {
					t.Fatalf("raise quota to %d: %v", m.quota, err)
				}
			},
			"": func(t *rapid.T) {
				stored, err := vouchers.GetByID(ctx, v.ID)
				if err != nil {
					t.Fatalf("read voucher: %v", err)
				}
				live, err := reservations.CountLive(ctx, v.ID, m.now)
				if err != nil {
					t.Fatalf("count live holds: %v", err)
				}
				if stored.Used != m.committed() || int64(live) != m.liveHolds() {
					t.Fatalf("used=%d live=%d, want %d committed and %d live", stored.Used, live, m.committed(), m.liveHolds())
				}
				if m.quota > 0 && stored.Used+int64(live) > m.quota {
					t.Fatalf("used=%d live=%d exceed the quota %d", stored.Used, live, m.quota)
				}
				for _, buyer := range buyers {
					n, err := reservations.CountActiveByBuyer(ctx, v.ID, buyer, m.now)
					if err != nil {
						t.Fatalf("count holds of %s: %v", buyer, err)
					}
					if int64(n) != m.ofBuyer(buyer) || (m.perUser > 0 && int64(n) > m.perUser) {
						t.Fatalf("%s holds %d, want %d within the limit %d", buyer, n, m.ofBuyer(buyer), m.perUser)
					}
				}
			},
		})
	})
}

func TestHoldsNeverExceedQuotaOrPerUserLimit(t *testing.T) {
	vouchers := storefake.NewInMemoryVoucherRepository()
	reservations := storefake.NewInMemoryReservationRepositoryWithVouchers(vouchers)
	noEvent := func(context.Context, store.Voucher) (outbox.Row, error) { return outbox.Row{}, nil }
	checkHolds(t, voucher.New(vouchers, reservations, auditx.NewGate(discardAudit{}, nil), noEvent, nil), vouchers, reservations)
}

func TestPostgresHoldsNeverExceedQuotaOrPerUserLimit(t *testing.T) {
	svc, pool, vouchers := raceSvc(t)
	limitRapid(t, 100, 30)
	checkHolds(t, svc, vouchers, store.NewPostgresReservationRepository(pool))
}
