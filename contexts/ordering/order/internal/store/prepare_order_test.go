package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestPrepareOrderStampsOnlyTheDeadlinesThatApply(t *testing.T) {
	const online = store.CodPaymentMethod + 1
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	stale := now.Add(-time.Hour)
	at := func(d time.Duration) *time.Time {
		v := now.Add(d)
		return &v
	}
	for _, tc := range []struct {
		name             string
		method           int32
		deadline, shipBy time.Duration
		wantDue, wantBy  *time.Time
	}{
		{"cash", store.CodPaymentMethod, 0, 48 * time.Hour, nil, at(48 * time.Hour)},
		{"online", online, 24 * time.Hour, 48 * time.Hour, at(24 * time.Hour), nil},
		{"online without a deadline", online, 0, 48 * time.Hour, nil, nil},
		{"cash without a ship-by time", store.CodPaymentMethod, 0, 0, nil, nil},
		{"cash with a negative ship-by time", store.CodPaymentMethod, 0, -time.Hour, nil, nil},
		{"negative deadline", online, -time.Hour, 48 * time.Hour, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := store.Order{PaymentMethod: tc.method, PaymentDueAt: &stale, ShipBy: &stale}

			if err := store.PrepareOrder(&o, now, tc.deadline, tc.shipBy); err != nil {
				t.Fatal(err)
			}

			requireStamp(t, "payment_due_at", o.PaymentDueAt, tc.wantDue)
			requireStamp(t, "ship_by", o.ShipBy, tc.wantBy)
			if !o.CreatedAt.Equal(now) || !o.UpdatedAt.Equal(now) {
				t.Errorf("created %v, updated %v, want %v", o.CreatedAt, o.UpdatedAt, now)
			}
		})
	}
}

func requireStamp(t *testing.T, name string, got, want *time.Time) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && !got.Equal(*want)) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestPrepareOrderLeavesTheCallersItemsUnchanged(t *testing.T) {
	items := []store.OrderItem{{ListingID: "lst_1"}, {ID: "kept", ListingID: "lst_2"}}
	o := store.Order{ID: "ord_1", Items: items}

	if err := store.PrepareOrder(&o, time.Now(), 0, 0); err != nil {
		t.Fatal(err)
	}

	if len(o.Items) != 2 || o.Items[0].ID == "" || o.Items[1].ID != "kept" {
		t.Fatalf("items = %+v, want a new id on the first and the given one on the second", o.Items)
	}
	for i := range o.Items {
		if o.Items[i].OrderID != "ord_1" {
			t.Errorf("item %d belongs to order %q, want ord_1", i, o.Items[i].OrderID)
		}
	}
	if items[0].ID != "" || items[0].OrderID != "" || items[1].OrderID != "" {
		t.Errorf("the caller's items changed: %+v", items)
	}
}

func TestPrepareOrderFillsOnlyMissingFields(t *testing.T) {
	var empty store.Order
	if err := store.PrepareOrder(&empty, time.Now(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if empty.ID == "" || empty.Currency != "VND" || empty.Status != store.OrderStatusPending {
		t.Errorf("defaults = id %q, currency %q, status %d", empty.ID, empty.Currency, empty.Status)
	}
	given := store.Order{ID: "ord_1", Currency: "USD", Status: store.OrderStatusPaid}
	if err := store.PrepareOrder(&given, time.Now(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if given.ID != "ord_1" || given.Currency != "USD" || given.Status != store.OrderStatusPaid {
		t.Errorf("given values changed: id %q, currency %q, status %d", given.ID, given.Currency, given.Status)
	}
}
