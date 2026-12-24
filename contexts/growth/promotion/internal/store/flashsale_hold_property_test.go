package store_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
)

type modelCampaign struct {
	store.FlashSaleCampaign
	cancelled bool
}

type modelStockHold struct {
	campaign int
	units    int64
	status   string
	endsAt   time.Time
}

type stockModel struct {
	now       time.Time
	campaigns []*modelCampaign
	holds     map[string]*modelStockHold
}

func (m *stockModel) active(h *modelStockHold) bool {
	return h.status == store.FlashHoldReserved && m.now.Before(h.endsAt)
}

func (m *stockModel) units(campaign int, match func(*modelStockHold) bool) int64 {
	var n int64
	for _, h := range m.holds {
		if h.campaign == campaign && match(h) {
			n += h.units
		}
	}
	return n
}

func (m *stockModel) sold(campaign int) int64 {
	return m.units(campaign, func(h *modelStockHold) bool { return h.status == store.FlashHoldCommitted })
}

func (m *stockModel) reserve(id string, campaign int, units int64) (created bool, err error) {
	if _, ok := m.holds[id]; ok {
		return false, nil
	}
	c := m.campaigns[campaign]
	if c.cancelled {
		return false, store.ErrCampaignCancelled
	}
	if m.sold(campaign)+m.units(campaign, m.active)+units > c.StockCap {
		return false, store.ErrFlashStockInsufficient
	}
	m.holds[id] = &modelStockHold{campaign: campaign, units: units, status: store.FlashHoldReserved, endsAt: m.now.Add(15 * time.Minute)}
	return true, nil
}

func (m *stockModel) commit(id string) bool {
	h, ok := m.holds[id]
	if ok && m.active(h) {
		h.status = store.FlashHoldCommitted
	}
	return ok && h.status == store.FlashHoldCommitted
}

func (m *stockModel) release(id string) bool {
	h, ok := m.holds[id]
	if ok && h.status != store.FlashHoldReleased {
		h.status, h.endsAt = store.FlashHoldReleased, m.now
	}
	return ok
}

func (m *stockModel) purge(before time.Time) int64 {
	var n int64
	for id, h := range m.holds {
		if h.status != store.FlashHoldCommitted && h.endsAt.Before(before) {
			delete(m.holds, id)
			n++
		}
	}
	return n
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

func checkFlashStock(t *testing.T, e flashHoldEnv, cancel func(ctx context.Context, id string, at time.Time) error) {
	t.Helper()
	ctx := t.Context()
	run := 0
	rapid.Check(t, func(rt *rapid.T) {
		run++
		m := &stockModel{now: holdT0, holds: map[string]*modelStockHold{}}
		for i := range 2 {
			c := e.campaign(t, rapid.Int64Range(1, 5).Draw(rt, fmt.Sprintf("cap %d", i)), 0)
			m.campaigns = append(m.campaigns, &modelCampaign{FlashSaleCampaign: c})
		}
		drawID := func(rt *rapid.T) string {
			return fmt.Sprintf("run%d-r%d", run, rapid.IntRange(1, 6).Draw(rt, "reservation"))
		}
		drawCampaign := func(rt *rapid.T) int { return rapid.IntRange(0, 1).Draw(rt, "campaign") }

		rt.Repeat(map[string]func(*rapid.T){
			"reserve": func(rt *rapid.T) {
				id, n := drawID(rt), drawCampaign(rt)
				c := m.campaigns[n]
				units := rapid.Int64Range(1, c.StockCap+1).Draw(rt, "units")
				stored, created, err := e.holds.Reserve(ctx, store.FlashHold{
					ReservationID: id, CampaignID: c.ID, ListingID: c.ListingID, Quantity: units,
				}, m.now)
				wantCreated, wantErr := m.reserve(id, n, units)
				if !errors.Is(err, wantErr) || created != wantCreated {
					rt.Fatalf("reserve %d units as %s = created %v, %v; want created %v, %v", units, id, created, err, wantCreated, wantErr)
				}
				if h := m.holds[id]; err == nil && (stored.Quantity != h.units || stored.Status != h.status) {
					rt.Fatalf("reserve %s returned %d units %s, want %d units %s", id, stored.Quantity, stored.Status, h.units, h.status)
				}
			},
			"commit": func(rt *rapid.T) {
				id := drawID(rt)
				got, err := e.holds.Commit(ctx, id, m.now)
				if want := m.commit(id); err != nil || got != want {
					rt.Fatalf("commit %s = %v, %v; want %v", id, got, err, want)
				}
			},
			"release": func(rt *rapid.T) {
				id := drawID(rt)
				got, err := e.holds.Release(ctx, id, m.now)
				if want := m.release(id); err != nil || got != want {
					rt.Fatalf("release %s = %v, %v; want %v", id, got, err, want)
				}
			},
			"wait": func(rt *rapid.T) {
				m.now = m.now.Add(rapid.SampledFrom([]time.Duration{time.Minute, 15*time.Minute - time.Second, 15 * time.Minute}).Draw(rt, "for"))
			},
			"cancel": func(rt *rapid.T) {
				if rapid.IntRange(0, 3).Draw(rt, "one in four") != 0 {
					rt.SkipNow()
				}
				c := m.campaigns[drawCampaign(rt)]
				if err := cancel(ctx, c.ID, m.now); err != nil {
					rt.Fatalf("cancel: %v", err)
				}
				c.cancelled = true
			},
			"purge": func(rt *rapid.T) {
				before := m.now.Add(-rapid.SampledFrom([]time.Duration{0, 10 * time.Minute}).Draw(rt, "keep"))
				got, err := e.holds.PurgeReleasedAndExpiredHolds(ctx, before)
				if want := m.purge(before); err != nil || got != want {
					rt.Fatalf("purge removed %d, %v; want %d", got, err, want)
				}
			},
			"": func(rt *rapid.T) {
				for n, c := range m.campaigns {
					stored, err := e.campaigns.GetByID(ctx, c.ID)
					if err != nil {
						rt.Fatalf("read campaign: %v", err)
					}
					held, err := e.holds.ActiveHeld(ctx, c.ID, m.now)
					if err != nil {
						rt.Fatalf("read active holds: %v", err)
					}
					if stored.StockSold != m.sold(n) || held != m.units(n, m.active) {
						rt.Fatalf("campaign %d: sold %d held %d, want sold %d held %d", n, stored.StockSold, held, m.sold(n), m.units(n, m.active))
					}
					if stored.StockSold < 0 || stored.StockSold+held > c.StockCap {
						rt.Fatalf("campaign %d: sold %d and held %d do not fit the cap %d", n, stored.StockSold, held, c.StockCap)
					}
				}
			},
		})
		m.now = m.now.Add(time.Hour)
		if _, err := e.holds.PurgeReleasedAndExpiredHolds(ctx, m.now); err != nil {
			rt.Fatalf("clear holds of the run: %v", err)
		}
	})
}

func TestFlashStockSoldAndHeldNeverExceedTheCap(t *testing.T) {
	campaigns := storefake.NewInMemoryFlashSaleRepository()
	checkFlashStock(t, flashHoldEnv{campaigns: campaigns, holds: storefake.NewInMemoryFlashHoldRepository(campaigns)},
		func(_ context.Context, id string, at time.Time) error { return campaigns.MarkCancelled(id, at) })
}

func TestPostgresFlashStockSoldAndHeldNeverExceedTheCap(t *testing.T) {
	pool := newTestPool(t)
	campaigns := store.NewPostgresFlashSaleRepository(pool, newOutbox(t, pool))
	limitRapid(t, 200, 30)
	checkFlashStock(t, flashHoldEnv{campaigns: campaigns, holds: store.NewPostgresFlashHoldRepository(pool)},
		func(ctx context.Context, id string, at time.Time) error {
			_, err := campaigns.Cancel(ctx, id, at)
			return err
		})
}
