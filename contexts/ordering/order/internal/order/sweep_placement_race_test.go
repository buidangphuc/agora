package order_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type sweepRace struct {
	start  func()
	paused chan struct{}
	resume chan struct{}
	done   chan struct{}
	once   sync.Once
}

func (r *sweepRace) pause() {
	close(r.paused)
	<-r.resume
}

func (r *sweepRace) run() {
	go r.start()
	select {
	case <-r.paused:
	case <-r.done:
	}
}

func (r *sweepRace) finish() {
	r.once.Do(func() { close(r.resume) })
	<-r.done
}

type sweepStep int

const (
	sweepRead sweepStep = iota
	sweepRelease
	sweepSettle
	sweepFinished
)

type pausedSweepSagas struct {
	store.SagaRepository
	race *sweepRace
	at   sweepStep
}

func (s pausedSweepSagas) FindReleasable(ctx context.Context, now time.Time, limit int) ([]store.Reservation, error) {
	if s.at == sweepSettle {
		return nil, nil
	}
	found, err := s.SagaRepository.FindReleasable(ctx, now, limit)
	if s.at == sweepRead {
		s.race.pause()
	}
	return found, err
}

func (s pausedSweepSagas) ListReservationsBySaga(ctx context.Context, sagaID string) ([]store.Reservation, error) {
	found, err := s.SagaRepository.ListReservationsBySaga(ctx, sagaID)
	if s.at == sweepSettle {
		s.race.pause()
	}
	return found, err
}

type racedPlacer struct {
	store.OrderPlacer
	before func()
	race   *sweepRace
}

func (p racedPlacer) PlaceOrders(ctx context.Context, sagaID string, placed []store.PlacedOrder) ([]store.Order, error) {
	p.before()
	out, err := p.OrderPlacer.PlaceOrders(ctx, sagaID, placed)
	p.race.finish()
	return out, err
}

func TestAnOrderNeverExistsWithItsStockBackOnSale(t *testing.T) {
	const initial, quantity = 5, 2
	for _, tc := range []struct {
		name           string
		whileReserving bool
		pausedAt       sweepStep
		lost           bool
	}{
		{"the sweep read the held reservation before the placement", false, sweepRead, false},
		{"the sweep is releasing the held reservation during the placement", false, sweepRelease, false},
		{"the sweep read the reservation before its stock was held", true, sweepRead, false},
		{"the sweep is releasing a reservation whose stock is then held", true, sweepRelease, true},
		{"the sweep finished before the stock was held", true, sweepFinished, true},
		{"the sweep settles the stale attempt during the placement", false, sweepSettle, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			domain := upstreamtest.NewDomain(map[string]int32{"lst_1": initial})
			orders, sagas := fake.NewInMemoryOrderRepository(), fake.NewInMemorySagaRepository()
			sagas.BindOrders(orders)
			race := &sweepRace{paused: make(chan struct{}), resume: make(chan struct{}), done: make(chan struct{})}

			if tc.pausedAt == sweepRelease {
				domain.ReleaseErr = func(string) error {
					select {
					case <-race.paused:
					default:
						race.pause()
					}
					return nil
				}
			}
			startAtPlacement := race.run
			if tc.whileReserving {
				domain.ReserveErr = func(*listingv1.ReserveStockRequest) error { race.run(); return nil }
				startAtPlacement = func() {}
			}
			cart := &fakeCartRepo{items: []store.CartItem{{ID: "ci_1", ListingID: "lst_1", Quantity: quantity, SellerID: "s1", UnitPrice: 1000}}}
			svc := newSvc(t, orders, cart, nil, nil, domain, nil, slog.New(slog.DiscardHandler),
				order.WithSagaRepository(pausedSweepSagas{sagas, race, tc.pausedAt}),
				order.WithOrderPlacer(racedPlacer{fake.NewInMemoryOrderPlacer(orders, sagas), startAtPlacement, race}))
			race.start = func() {
				defer close(race.done)
				if _, err := svc.SweepExpiredReservations(ctx, time.Now().Add(time.Hour)); err != nil {
					t.Error(err)
				}
			}

			placed, err := svc.CreateOrdersFromCart(ctx, "buyer_1", addr(), nil, 1, "")
			if err != nil && !errors.Is(err, order.ErrReservationLost) {
				t.Fatalf("checkout: %v, want an order or ErrReservationLost", err)
			}
			race.finish()
			if tc.lost && !errors.Is(err, order.ErrReservationLost) {
				t.Fatalf("checkout of a reservation the sweep took = %v, want ErrReservationLost", err)
			}
			if want := int32(initial - quantity*len(placed)); domain.Stock("lst_1") != want {
				t.Fatalf("stock = %d with %d orders of %d placed, want %d", domain.Stock("lst_1"), len(placed), quantity, want)
			}
		})
	}
}
