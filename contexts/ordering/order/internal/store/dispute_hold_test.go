package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestTheHoldsOfAReturnAnswerAboutThem(t *testing.T) {
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(n int) *time.Time { d := day.AddDate(0, 0, n); return &d }
	holds := store.Holds{
		{DisputeID: "lost", ClosedAt: at(1), End: store.HoldDisputeRejected, Until: at(9)},
		{DisputeID: "staff", ClosedAt: at(3), End: store.HoldClosedByStaff, Until: at(5)},
		{DisputeID: "open", ConfirmedAt: at(4)},
	}
	if open := holds.Open(); open == nil || open.DisputeID != "open" {
		t.Errorf("Open = %+v", open)
	}
	if !holds.Shown() || (store.Holds{{DisputeID: "new"}}).Shown() || holds[:2].Open() != nil {
		t.Error("only an open and confirmed hold is shown")
	}
	if !holds.SettledSince(*at(1)) || holds.SettledSince(*at(2)) {
		t.Error("settled by a rejected dispute on day 1 and by nothing later")
	}
	if got := holds.RejectedAt(); got == nil || !got.Equal(*at(1)) {
		t.Errorf("RejectedAt = %v", got)
	}
	if got := holds.Until(); got == nil || !got.Equal(*at(9)) {
		t.Errorf("Until = %v", got)
	}
}
