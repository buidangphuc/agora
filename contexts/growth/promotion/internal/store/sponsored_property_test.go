package store_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
)

type adModel struct {
	bid, budget, clicks int64
	status              int32
	charged             map[string]bool
}

func (m *adModel) canPay() bool { return m.bid*(m.clicks+1) <= m.budget }

func (m *adModel) click(token string, billable bool) bool {
	if !billable || m.charged[token] || m.status != store.AdCampaignStatusActive {
		return false
	}
	m.clicks++
	m.charged[token] = true
	if !m.canPay() {
		m.status = store.AdCampaignStatusPausedBudget
	}
	return true
}

func (m *adModel) resume() error {
	if m.status == store.AdCampaignStatusPaused && m.canPay() {
		m.status = store.AdCampaignStatusActive
	}
	if m.status != store.AdCampaignStatusActive {
		return store.ErrAdCampaignState
	}
	return nil
}

func checkAdBudget(t *testing.T, repo store.AdCampaignRepository) {
	t.Helper()
	ctx := t.Context()
	run := 0
	rapid.Check(t, func(rt *rapid.T) {
		run++
		bid := rapid.Int64Range(1, 1000).Draw(rt, "bid")
		m := &adModel{
			bid: bid, budget: rapid.Int64Range(bid, 5*bid).Draw(rt, "budget"),
			status: store.AdCampaignStatusActive, charged: map[string]bool{},
		}
		seller, category := fmt.Sprintf("seller-%d", run), fmt.Sprintf("category-%d", run)
		ad, err := repo.Create(ctx, store.AdCampaign{
			SellerID: seller, ListingID: fmt.Sprintf("listing-%d", run), CategoryID: category, Bid: m.bid, Budget: m.budget,
		})
		if err != nil {
			rt.Fatalf("create campaign: %v", err)
		}
		var tokens []string
		click := func(rt *rapid.T, by string, at time.Time, billable bool) {
			if len(tokens) == 0 {
				rt.SkipNow()
			}
			token := rapid.SampledFrom(tokens).Draw(rt, "token")
			got, err := repo.RecordClick(ctx, token, by, at)
			if want := m.click(token, billable); err != nil || got.Charged != want || got.ListingID != ad.ListingID {
				rt.Fatalf("click %s by %q = %+v, %v; want charged %v", token, by, got, err, want)
			}
		}
		serve := func(rt *rapid.T) {
			rows, err := repo.ListServable(ctx, category, 10)
			if want := m.status == store.AdCampaignStatusActive; err != nil || (len(rows) == 1) != want {
				rt.Fatalf("servable campaigns = %d, %v; want served %v", len(rows), err, want)
			}
			if len(rows) == 0 {
				return
			}
			token := fmt.Sprintf("run%d-t%d", run, len(tokens))
			if err := repo.IssueImpressions(ctx, []store.ImpressionIssue{{Token: token, CampaignID: ad.ID, ListingID: ad.ListingID}}); err != nil {
				rt.Fatalf("issue impression: %v", err)
			}
			tokens = append(tokens, token)
		}

		rt.Repeat(map[string]func(*rapid.T){
			"serve":       serve,
			"serve again": serve,
			"click": func(rt *rapid.T) {
				click(rt, rapid.SampledFrom([]string{"", "buyer-1"}).Draw(rt, "by"), time.Now(), true)
			},
			"own click":     func(rt *rapid.T) { click(rt, seller, time.Now(), false) },
			"expired click": func(rt *rapid.T) { click(rt, "buyer-1", time.Now().Add(store.ImpressionTTL+time.Hour), false) },
			"pause": func(rt *rapid.T) {
				got, err := repo.Pause(ctx, ad.ID, seller)
				m.status = store.AdCampaignStatusPaused
				if err != nil || got.Status != m.status {
					rt.Fatalf("pause = status %d, %v", got.Status, err)
				}
			},
			"resume": func(rt *rapid.T) {
				got, err := repo.Resume(ctx, ad.ID, seller)
				if want := m.resume(); !errors.Is(err, want) || got.Status != m.status {
					rt.Fatalf("resume = status %d, %v; want status %d, %v", got.Status, err, m.status, want)
				}
			},
			"": func(rt *rapid.T) {
				got, err := repo.GetByID(ctx, ad.ID)
				if err != nil {
					rt.Fatalf("read campaign: %v", err)
				}
				if got.Clicks != m.clicks || got.Spent != m.bid*m.clicks || got.Status != m.status {
					rt.Fatalf("clicks %d spent %d status %d, want clicks %d at bid %d and status %d", got.Clicks, got.Spent, got.Status, m.clicks, m.bid, m.status)
				}
				if got.Spent > m.budget {
					rt.Fatalf("spent %d exceeds the budget %d", got.Spent, m.budget)
				}
				if got.Status == store.AdCampaignStatusActive && m.budget-got.Spent < m.bid {
					rt.Fatalf("ACTIVE with %d left for a bid of %d", m.budget-got.Spent, m.bid)
				}
				if got.Impressions != int64(len(tokens)) {
					rt.Fatalf("impressions %d, want %d", got.Impressions, len(tokens))
				}
			},
		})
	})
}

func TestAdSpendIsBidTimesClicksWithinTheBudget(t *testing.T) {
	checkAdBudget(t, storefake.NewInMemoryAdCampaignRepository())
}

func TestPostgresAdSpendIsBidTimesClicksWithinTheBudget(t *testing.T) {
	repo := store.NewPostgresAdCampaignRepository(newTestPool(t))
	limitRapid(t, 200, 30)
	checkAdBudget(t, repo)
}
