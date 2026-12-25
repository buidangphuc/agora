package rpc_test

import (
	"testing"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func (f queueFixture) queue(t *testing.T, rows int) {
	t.Helper()
	if rows > 0 {
		f.credit(t, "seller-1", int64(rows), settledLongAgo)
	}
	for range rows {
		f.request(t, "seller-1", 1)
	}
}

func (f queueFixture) page(t *testing.T, cursor string, size int32) (int, *commonv1.PageResponse) {
	t.Helper()
	res, err := f.h.ListPayouts(adminCtx(), &paymentv1.ListPayoutsRequest{
		Status: paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING, Page: &commonv1.PageRequest{Cursor: cursor, PageSize: size},
	})
	if err != nil {
		t.Fatal(err)
	}
	return len(res.GetRows()), res.GetPage()
}

func TestThePayoutQueueOffersANextPageOnlyWhenMoreRowsExist(t *testing.T) {
	cases := map[string]struct {
		rows  int
		pages []int
	}{
		"empty queue":               {0, []int{0}},
		"one exactly full page":     {2, []int{2}},
		"a last page with one row":  {3, []int{2, 1}},
		"an exactly full last page": {4, []int{2, 2}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newQueueFixture(t)
			f.queue(t, tc.rows)
			cursor := ""
			for i, want := range tc.pages {
				got, page := f.page(t, cursor, 2)
				if got != want || page.GetTotal() != int64(tc.rows) {
					t.Fatalf("page %d has %d rows of %d, want %d of %d", i+1, got, page.GetTotal(), want, tc.rows)
				}
				cursor = page.GetNextCursor()
				if last := i == len(tc.pages)-1; (cursor == "") != last {
					t.Fatalf("page %d of %d has the next cursor %q", i+1, len(tc.pages), cursor)
				}
			}
		})
	}
}

func TestThePayoutQueuePageSizeDefaultsTo20AndStopsAt100(t *testing.T) {
	f := newQueueFixture(t)
	f.queue(t, 101)
	for size, want := range map[int32]int{0: 20, -1: 20, 100: 100, 500: 100} {
		got, page := f.page(t, "", size)
		if got != want || page.GetTotal() != 101 || page.GetNextCursor() == "" {
			t.Errorf("size %d: %d rows of %d, next %q, want %d of 101 and a next page", size, got, page.GetTotal(), page.GetNextCursor(), want)
		}
	}
}
