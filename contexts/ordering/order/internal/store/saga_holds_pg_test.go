package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestSagaHoldsAreRecordedOnceAndClearedOneByOne(t *testing.T) {
	_, pg := settleRepo(t)
	for name, sagas := range map[string]store.SagaRepository{"postgres": pg, "fake": fake.NewInMemorySagaRepository()} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			sg, _, err := sagas.CreateSaga(ctx, store.Saga{BuyerID: "b"})
			if err != nil {
				t.Fatal(err)
			}
			for _, ids := range [][]string{{"f1", "f2"}, {"f2", "f3"}} {
				if err := sagas.RecordFlashHolds(ctx, sg.ID, ids); err != nil {
					t.Fatal(err)
				}
			}
			if err := sagas.RecordVoucherHolds(ctx, sg.ID, []string{"v1", "f1"}); err != nil {
				t.Fatal(err)
			}
			if err := sagas.ClearFlashHold(ctx, sg.ID, "f1"); err != nil {
				t.Fatal(err)
			}
			got, err := sagas.GetSaga(ctx, sg.ID)
			if err != nil {
				t.Fatal(err)
			}
			slices.Sort(got.FlashHolds)
			slices.Sort(got.VoucherHolds)
			if !slices.Equal(got.FlashHolds, []string{"f2", "f3"}) || !slices.Equal(got.VoucherHolds, []string{"f1", "v1"}) {
				t.Fatalf("flash=%v voucher=%v", got.FlashHolds, got.VoucherHolds)
			}
			if err := sagas.RecordFlashHolds(ctx, "missing", []string{"x"}); !errors.Is(err, store.ErrSagaNotFound) {
				t.Fatalf("unknown saga: %v", err)
			}
		})
	}
}
