package order_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

var errStoreDown = errors.New("connection reset by peer")

type faultyOrders struct {
	*fake.InMemoryOrderRepository
	listErr  map[string]error
	getErr   map[string]error
	writeErr map[string]error
}

func newFaultyOrders() *faultyOrders {
	return &faultyOrders{
		InMemoryOrderRepository: fake.NewInMemoryOrderRepository(),
		listErr:                 map[string]error{}, getErr: map[string]error{}, writeErr: map[string]error{},
	}
}

func (f *faultyOrders) GetOrder(ctx context.Context, id string) (store.Order, error) {
	if err := f.getErr[id]; err != nil {
		return store.Order{}, err
	}
	return f.InMemoryOrderRepository.GetOrder(ctx, id)
}

func (f *faultyOrders) UpdateOrderStatusFrom(ctx context.Context, id string, to store.OrderStatus, from []store.OrderStatus, tracking string, opts ...store.StatusOption) (store.Order, error) {
	if err := f.writeErr[id]; err != nil {
		return store.Order{}, err
	}
	return f.InMemoryOrderRepository.UpdateOrderStatusFrom(ctx, id, to, from, tracking, opts...)
}

func (f *faultyOrders) ListOrdersByCheckout(ctx context.Context, id string) ([]store.Order, error) {
	if err := f.listErr["checkout"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.ListOrdersByCheckout(ctx, id)
}

func (f *faultyOrders) FindExpired(ctx context.Context, now time.Time, limit int) ([]store.Order, error) {
	if err := f.listErr["expired"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.FindExpired(ctx, now, limit)
}

func (f *faultyOrders) FindReminderDue(ctx context.Context, now time.Time, before time.Duration, limit int) ([]store.Order, error) {
	if err := f.listErr["reminder"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.FindReminderDue(ctx, now, before, limit)
}

func (f *faultyOrders) FindLateShipments(ctx context.Context, now time.Time, limit int) ([]store.Order, error) {
	if err := f.listErr["late"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.FindLateShipments(ctx, now, limit)
}

func (f *faultyOrders) ListAutoCompletable(ctx context.Context, now time.Time, limit int) ([]store.Order, error) {
	if err := f.listErr["complete"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.ListAutoCompletable(ctx, now, limit)
}

func (f *faultyOrders) ListCancellableOfBannedSellers(ctx context.Context, limit int) ([]store.Order, error) {
	if err := f.listErr["banned"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.ListCancellableOfBannedSellers(ctx, limit)
}

func (f *faultyOrders) ListVoucherUnsettled(ctx context.Context, after store.VoucherSettleCursor, limit int) ([]store.Order, error) {
	if err := f.listErr["voucher"]; err != nil {
		return nil, err
	}
	return f.InMemoryOrderRepository.ListVoucherUnsettled(ctx, after, limit)
}

type faultyReturns struct {
	*fake.InMemoryReturnRepository
	listErr map[string]error
	moveErr map[string]error
}

func newFaultyReturns() *faultyReturns {
	return &faultyReturns{
		InMemoryReturnRepository: fake.NewInMemoryReturnRepository(store.WithReturnAutoApproveAfter(time.Nanosecond)),
		listErr:                  map[string]error{}, moveErr: map[string]error{},
	}
}

func (f *faultyReturns) ListAutoApprovable(ctx context.Context, now time.Time, limit int) ([]store.OrderReturn, error) {
	if err := f.listErr["approve"]; err != nil {
		return nil, err
	}
	return f.InMemoryReturnRepository.ListAutoApprovable(ctx, now, limit)
}

func (f *faultyReturns) ListAutoRefundable(ctx context.Context, now time.Time, limit int) ([]store.OrderReturn, error) {
	if err := f.listErr["refund"]; err != nil {
		return nil, err
	}
	return f.InMemoryReturnRepository.ListAutoRefundable(ctx, now, limit)
}

func (f *faultyReturns) TransitionReturn(ctx context.Context, id string, from, to store.ReturnStatus, actor orderv1.UndoActor) (store.OrderReturn, error) {
	if err := f.moveErr[id]; err != nil {
		return store.OrderReturn{}, err
	}
	return f.InMemoryReturnRepository.TransitionReturn(ctx, id, from, to, actor)
}

func (f *faultyReturns) RefundReturn(ctx context.Context, id string, actor orderv1.UndoActor) (store.OrderReturn, error) {
	if err := f.moveErr[id]; err != nil {
		return store.OrderReturn{}, err
	}
	return f.InMemoryReturnRepository.RefundReturn(ctx, id, actor)
}

type faultySagas struct {
	*fake.InMemorySagaRepository
	listByOrder error
	listBySaga  map[string]error
	finish      map[string]error
	mark        map[store.ReservationStatus]error
}

func newFaultySagas() *faultySagas {
	return &faultySagas{
		InMemorySagaRepository: fake.NewInMemorySagaRepository(),
		listBySaga:             map[string]error{}, finish: map[string]error{}, mark: map[store.ReservationStatus]error{},
	}
}

func (f *faultySagas) ListReservationsByOrder(ctx context.Context, id string) ([]store.Reservation, error) {
	if f.listByOrder != nil {
		return nil, f.listByOrder
	}
	return f.InMemorySagaRepository.ListReservationsByOrder(ctx, id)
}

func (f *faultySagas) ListReservationsBySaga(ctx context.Context, id string) ([]store.Reservation, error) {
	if err := f.listBySaga[id]; err != nil {
		return nil, err
	}
	return f.InMemorySagaRepository.ListReservationsBySaga(ctx, id)
}

func (f *faultySagas) UpdateSagaStatus(ctx context.Context, id string, to store.SagaStatus) error {
	if err := f.finish[id]; err != nil {
		return err
	}
	return f.InMemorySagaRepository.UpdateSagaStatus(ctx, id, to)
}

func (f *faultySagas) UpdateReservationStatus(ctx context.Context, id string, to store.ReservationStatus) error {
	if err := f.mark[to]; err != nil {
		return err
	}
	return f.InMemorySagaRepository.UpdateReservationStatus(ctx, id, to)
}

func (f *faultySagas) FindStalePendingSagas(ctx context.Context, before time.Time, limit int) ([]store.Saga, error) {
	sagas, err := f.InMemorySagaRepository.FindStalePendingSagas(ctx, before, limit)
	slices.SortFunc(sagas, func(a, b store.Saga) int { return strings.Compare(a.ID, b.ID) })
	return sagas, err
}
