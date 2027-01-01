package querytest

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

// Event is a single flattened warehouse row as the in-memory repository sees it.
// It mirrors the subset of `tracking_events` (+ its properties bag) the seller
// queries read, letting unit tests build fixtures without a live warehouse.
type Event struct {
	SellerID      string
	EventType     warehouse.EventType
	TransactionID string // GA4 transaction_id; distinct non-empty ids are counted once
	OrderID       string // non-empty marks a purchase/order
	Revenue       int64  // minor units (0 when not an order line)
	SKU           string
	ListingID     string
	Units         int64
	OccurredAt    time.Time
}

// MemoryRepository is an in-memory Repository over a fixed set of Events, used
// by the unit tests (and as a safe, warehouse-free fallback).
type MemoryRepository struct {
	events []Event
}

// NewMemoryRepository builds a repository over the given events. Order rows are
// netted per order, listing and SKU, as the view order_facts_net does.
func NewMemoryRepository(events ...Event) *MemoryRepository {
	return &MemoryRepository{events: netOrders(events)}
}

func netOrders(events []Event) []Event {
	type line struct{ order, listing, sku string }
	kept := make([]Event, 0, len(events))
	at := map[line]int{}
	for _, e := range events {
		if e.OrderID == "" {
			kept = append(kept, e)
			continue
		}
		key := line{e.OrderID, e.ListingID, e.SKU}
		i, seen := at[key]
		if !seen {
			at[key] = len(kept)
			kept = append(kept, e)
			continue
		}
		kept[i].Revenue += e.Revenue
		kept[i].Units += e.Units
		if e.OccurredAt.Before(kept[i].OccurredAt) {
			kept[i].OccurredAt = e.OccurredAt
		}
	}
	return slices.DeleteFunc(kept, func(e Event) bool { return e.OrderID != "" && e.Units <= 0 && e.Revenue <= 0 })
}

// inWindow reports whether e belongs to sellerID and falls in [from, to].
func (e Event) inWindow(sellerID string, from, to time.Time) bool {
	if e.SellerID != sellerID {
		return false
	}
	t := e.OccurredAt.UTC()
	if t.Before(from) || t.After(to) {
		return false
	}
	return true
}

// SellerFunnel counts impressions/views/adds by event type and orders as the
// distinct set of non-empty order_ids.
func (m *MemoryRepository) SellerFunnel(_ context.Context, sellerID string, from, to time.Time) (query.Funnel, error) {
	var f query.Funnel
	orders := map[string]struct{}{}
	checkoutTx, purchaseTx := map[string]struct{}{}, map[string]struct{}{}
	for _, e := range m.events {
		if !e.inWindow(sellerID, from, to) {
			continue
		}
		switch e.EventType {
		case warehouse.EventImpression:
			f.Impressions++
		case warehouse.EventView:
			f.Views++
		case warehouse.EventAddToCart:
			f.Adds++
		case warehouse.EventBeginCheckout:
			countDistinct(&f.BeginCheckouts, checkoutTx, e.TransactionID)
		case warehouse.EventPurchase:
			countDistinct(&f.Purchases, purchaseTx, e.TransactionID)
		}
		if e.OrderID != "" {
			orders[e.OrderID] = struct{}{}
		}
	}
	f.Orders = int64(len(orders))
	return f, nil
}

// RevenueBreakdown aggregates revenue by Vietnam day (over order rows) and the
// top-N SKUs by revenue.
func (m *MemoryRepository) RevenueBreakdown(_ context.Context, sellerID string, from, to time.Time, topN int) (query.Breakdown, error) {
	type dayAgg struct {
		revenue int64
		orders  map[string]struct{}
	}
	type skuAgg struct {
		listingID string
		revenue   int64
		units     int64
	}
	days := map[string]*dayAgg{}
	skus := map[string]*skuAgg{}

	for _, e := range m.events {
		if !e.inWindow(sellerID, from, to) {
			continue
		}
		// Revenue-by-day is keyed on order rows (a purchase carries an order_id).
		if e.OrderID != "" {
			key := vntime.Day(e.OccurredAt).Format("2006-01-02")
			d := days[key]
			if d == nil {
				d = &dayAgg{orders: map[string]struct{}{}}
				days[key] = d
			}
			d.revenue += e.Revenue
			d.orders[e.OrderID] = struct{}{}
		}
		if e.SKU != "" {
			s := skus[e.SKU]
			if s == nil {
				s = &skuAgg{listingID: e.ListingID}
				skus[e.SKU] = s
			}
			s.revenue += e.Revenue
			s.units += e.Units
		}
	}

	var b query.Breakdown
	for day, agg := range days {
		b.Days = append(b.Days, query.DayRevenue{
			Day:        day,
			Revenue:    agg.revenue,
			OrderCount: int64(len(agg.orders)),
		})
	}
	sort.Slice(b.Days, func(i, j int) bool { return b.Days[i].Day < b.Days[j].Day })

	for sku, agg := range skus {
		b.TopSkus = append(b.TopSkus, query.TopSku{
			SKU:       sku,
			ListingID: agg.listingID,
			Revenue:   agg.revenue,
			UnitsSold: agg.units,
		})
	}
	// Deterministic top-N: revenue desc, then SKU asc as a tiebreak.
	sort.Slice(b.TopSkus, func(i, j int) bool {
		if b.TopSkus[i].Revenue != b.TopSkus[j].Revenue {
			return b.TopSkus[i].Revenue > b.TopSkus[j].Revenue
		}
		return b.TopSkus[i].SKU < b.TopSkus[j].SKU
	})
	if topN > 0 && len(b.TopSkus) > topN {
		b.TopSkus = b.TopSkus[:topN]
	}
	return b, nil
}

// PlatformOrderSummary sums every order row with OccurredAt >= since.
func (m *MemoryRepository) PlatformOrderSummary(_ context.Context, since time.Time) (query.OrderSummary, error) {
	var s query.OrderSummary
	orders := map[string]struct{}{}
	for _, e := range m.events {
		if e.OrderID == "" || e.OccurredAt.UTC().Before(since) {
			continue
		}
		orders[e.OrderID] = struct{}{}
		s.GMV += e.Revenue
	}
	s.OrderCount = int64(len(orders))
	return s, nil
}

// RecentOrders groups order rows by order id, newest first.
func (m *MemoryRepository) RecentOrders(_ context.Context, limit int) ([]query.RecentOrder, error) {
	byID := map[string]*query.RecentOrder{}
	for _, e := range m.events {
		if e.OrderID == "" {
			continue
		}
		o := byID[e.OrderID]
		if o == nil {
			o = &query.RecentOrder{OrderID: e.OrderID, SellerID: e.SellerID, PaidAt: e.OccurredAt.UTC()}
			byID[e.OrderID] = o
		}
		o.Total += e.Revenue
		if e.SellerID < o.SellerID {
			o.SellerID = e.SellerID
		}
		if t := e.OccurredAt.UTC(); t.After(o.PaidAt) {
			o.PaidAt = t
		}
	}
	out := make([]query.RecentOrder, 0, len(byID))
	for _, o := range byID {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].PaidAt.Equal(out[j].PaidAt) {
			return out[i].PaidAt.After(out[j].PaidAt)
		}
		return out[i].OrderID < out[j].OrderID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// StockReport is always empty: the fake keeps no stock facts.
func (m *MemoryRepository) StockReport(context.Context, string, time.Time, query.StockView, int) (query.StockReport, error) {
	return query.StockReport{}, nil
}

// compile-time assertion that the fake satisfies the seam.
var _ query.Repository = (*MemoryRepository)(nil)

// countDistinct counts a row once per non-empty transaction id, and every row
// with an empty id.
func countDistinct(n *int64, seen map[string]struct{}, id string) {
	if id != "" {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
	}
	*n++
}
