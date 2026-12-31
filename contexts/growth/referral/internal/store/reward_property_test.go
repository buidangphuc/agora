package store_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const (
	rewardXU         = 10000
	modelDailyCap    = 1
	modelLifetimeCap = 3
)

type modelReward struct {
	referrer, referee, status string
	closedAt                  time.Time
	releasedDay               int64
}

type rewardsModel struct {
	now       time.Time
	referrals map[string]string
	status    map[string]string
	rewards   map[string]*modelReward
	completed []string
	buyers    map[string]string
	closed    map[string]bool
}

func vietnamDay(at time.Time) int64 { return (at.Unix() + 7*3600) / 86400 }

func (m *rewardsModel) count(match func(*modelReward) bool) int {
	n := 0
	for _, r := range m.rewards {
		if match(r) {
			n++
		}
	}
	return n
}

func (m *rewardsModel) live(referrer string) int {
	return m.count(func(r *modelReward) bool { return r.referrer == referrer && r.status != store.RewardVoid })
}

func (m *rewardsModel) signup(referee, referrer string) {
	if _, ok := m.referrals[referee]; ok || m.live(referrer) >= modelLifetimeCap {
		return
	}
	m.referrals[referee], m.status[referee] = referrer, store.StatusAttributed
}

func (m *rewardsModel) complete(order, buyer string) {
	m.completed = append(m.completed, order)
	m.buyers[order] = buyer
	if m.status[buyer] != store.StatusAttributed {
		return
	}
	referrer := m.referrals[buyer]
	if m.live(referrer) >= modelLifetimeCap {
		m.status[buyer] = store.StatusCapped
		return
	}
	m.rewards[order] = &modelReward{referrer: referrer, referee: buyer, status: store.RewardPending}
	m.status[buyer] = store.StatusQualified
}

func (m *rewardsModel) close(order string, allUndone bool, at time.Time) {
	if m.closed[order] {
		return
	}
	m.closed[order] = true
	r, ok := m.rewards[order]
	switch {
	case !ok || r.status != store.RewardPending:
	case allUndone:
		r.status = store.RewardVoid
		m.status[r.referee] = store.StatusAttributed
	default:
		r.closedAt = at
	}
}

func (m *rewardsModel) sweep() int {
	orders := slices.SortedFunc(maps.Keys(m.rewards), func(a, b string) int {
		return m.rewards[a].closedAt.Compare(m.rewards[b].closedAt)
	})
	released, today := 0, vietnamDay(m.now)
	for _, order := range orders {
		r := m.rewards[order]
		if r.status != store.RewardPending || r.closedAt.IsZero() {
			continue
		}
		sameDay := m.count(func(o *modelReward) bool {
			return o.referrer == r.referrer && o.status == store.RewardReleased && o.releasedDay == today
		})
		if sameDay < modelDailyCap {
			r.status, r.releasedDay = store.RewardReleased, today
			m.status[r.referee] = store.StatusRewarded
			released++
		}
	}
	return released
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

func checkReleasedEvents(t *rapid.T, b *backend) (paid map[string]int64) {
	t.Helper()
	paid = map[string]int64{}
	perDay, perReferee := map[string]int{}, map[string]int{}
	for _, e := range b.outbox(t) {
		if e.Type != typeReleased {
			continue
		}
		var ev referralv1.ReferralRewardReleased
		if err := proto.Unmarshal(e.Payload, &ev); err != nil {
			t.Fatalf("decode release: %v", err)
		}
		paid[ev.GetReferrerId()] += ev.GetAmountXu()
		day := fmt.Sprintf("%s on day %d", ev.GetReferrerId(), vietnamDay(ev.GetReleasedAt().AsTime()))
		if perDay[day]++; perDay[day] > modelDailyCap {
			t.Fatalf("%d releases for %s, daily cap %d", perDay[day], day, modelDailyCap)
		}
		if perReferee[ev.GetRefereeId()]++; perReferee[ev.GetRefereeId()] > 1 {
			t.Fatalf("referee %s paid its referrer twice", ev.GetRefereeId())
		}
	}
	return paid
}

func checkRewards(t *testing.T, b *backend) {
	t.Helper()
	ctx := context.Background()
	codes := map[string]string{"alice": "REFAAAA1111", "brian": "REFBBBB2222"}
	referrers := slices.Sorted(maps.Keys(codes))
	referees := []string{"r1", "r2", "r3", "r4", "r5", "r6"}
	rapid.Check(t, func(t *rapid.T) {
		b.reset(t)
		for user, code := range codes {
			if _, err := b.repo.CreateCode(ctx, user, code); err != nil {
				t.Fatalf("CreateCode: %v", err)
			}
		}
		m := &rewardsModel{
			now: t0, referrals: map[string]string{}, status: map[string]string{},
			rewards: map[string]*modelReward{}, buyers: map[string]string{}, closed: map[string]bool{},
		}
		signups, closings := 0, 0
		completed := map[string]store.OrderCompletedInput{}
		knownOrder := func(t *rapid.T) string {
			if len(m.completed) == 0 {
				t.SkipNow()
			}
			return rapid.SampledFrom(m.completed).Draw(t, "order")
		}

		signup := func(t *rapid.T, referee string) {
			referrer := rapid.SampledFrom(referrers).Draw(t, "referrer")
			signups++
			err := b.repo.ApplyUserRegistered(ctx, store.UserRegisteredInput{
				EventID: fmt.Sprintf("ur-%d", signups), UserID: referee, ReferralCode: codes[referrer],
				RegisteredAt: m.now, At: m.now, LifetimeCap: modelLifetimeCap,
			})
			if err != nil {
				t.Fatalf("ApplyUserRegistered: %v", err)
			}
			m.signup(referee, referrer)
		}
		complete := func(t *rapid.T, buyer string) {
			n := len(m.completed) + 1
			in := store.OrderCompletedInput{
				EventID: fmt.Sprintf("oc-%d", n), OrderID: fmt.Sprintf("o-%d", n), BuyerID: buyer, CompletedAt: m.now,
				ReleaseAt: m.now, At: m.now, OrderTotal: paidOrder, RewardXU: rewardXU, LifetimeCap: modelLifetimeCap,
			}
			if err := b.repo.ApplyOrderCompleted(ctx, in); err != nil {
				t.Fatalf("ApplyOrderCompleted: %v", err)
			}
			completed[in.OrderID] = in
			m.complete(in.OrderID, buyer)
		}

		t.Repeat(map[string]func(*rapid.T){
			"signup":            func(t *rapid.T) { signup(t, rapid.SampledFrom(referees).Draw(t, "referee")) },
			"complete an order": func(t *rapid.T) { complete(t, rapid.SampledFrom(referees).Draw(t, "buyer")) },
			"signup and complete an order": func(t *rapid.T) {
				referee := rapid.SampledFrom(referees).Draw(t, "referee")
				signup(t, referee)
				complete(t, referee)
			},
			"redeliver an order": func(t *rapid.T) {
				if err := b.repo.ApplyOrderCompleted(ctx, completed[knownOrder(t)]); err != nil {
					t.Fatalf("redelivered order: %v", err)
				}
			},
			"close an order": func(t *rapid.T) {
				order := knownOrder(t)
				allUndone := rapid.Bool().Draw(t, "all goods undone")
				closings++
				at := m.now.Add(time.Duration(closings) * time.Millisecond)
				err := b.repo.ApplyReturnsClosed(ctx, store.ReturnsClosedInput{EventID: "rc-" + order, OrderID: order, ClosedAt: at, AllGoodsUndone: allUndone, At: m.now})
				if err != nil {
					t.Fatalf("ApplyReturnsClosed: %v", err)
				}
				m.close(order, allUndone, at)
			},
			"sweep": func(t *rapid.T) {
				got, err := b.repo.ReleaseDue(ctx, releaseIn(m.now, modelDailyCap, modelLifetimeCap))
				if want := m.sweep(); err != nil || got != want {
					t.Fatalf("sweep released %d, %v; want %d", got, err, want)
				}
			},
			"wait": func(t *rapid.T) {
				m.now = m.now.Add(rapid.SampledFrom([]time.Duration{time.Hour, 7 * time.Hour, 24 * time.Hour}).Draw(t, "for"))
			},
			"": func(t *rapid.T) {
				perReferee := map[string]int{}
				for _, order := range m.completed {
					want, got := "", ""
					if r, ok := m.rewards[order]; ok {
						want = r.status
					}
					rw, err := b.repo.GetRewardByOrder(ctx, order)
					if err == nil {
						got = rw.Status
					} else if !errors.Is(err, store.ErrRewardNotFound) {
						t.Fatalf("GetRewardByOrder: %v", err)
					}
					if got != want {
						t.Fatalf("reward of order %s by %s = %q, want %q", order, m.buyers[order], got, want)
					}
					if got != "" && got != store.RewardVoid {
						perReferee[rw.RefereeID]++
					}
				}
				for _, referee := range referees {
					if perReferee[referee] > 1 {
						t.Fatalf("referee %s has %d rewards that are not void, want at most 1", referee, perReferee[referee])
					}
					ref, err := b.repo.GetReferral(ctx, referee)
					if err != nil && !errors.Is(err, store.ErrReferralNotFound) {
						t.Fatalf("GetReferral: %v", err)
					}
					if ref.Status != m.status[referee] || ref.ReferrerID != m.referrals[referee] {
						t.Fatalf("referral of %s = %+v, want %q by %q", referee, ref, m.status[referee], m.referrals[referee])
					}
				}
				paid := checkReleasedEvents(t, b)
				for _, referrer := range referrers {
					totals, err := b.repo.RewardTotals(ctx, referrer)
					if err != nil {
						t.Fatalf("RewardTotals: %v", err)
					}
					if live := (totals.PendingXU + totals.ReleasedXU) / rewardXU; live > modelLifetimeCap {
						t.Fatalf("%s holds %d rewards, lifetime cap %d", referrer, live, modelLifetimeCap)
					}
					if totals.ReleasedXU != paid[referrer] {
						t.Fatalf("%s has %d released but %d in release events", referrer, totals.ReleasedXU, paid[referrer])
					}
				}
			},
		})
	})
}

func TestRewardsStayWithinCapsAndMatchTheirReleaseEvents(t *testing.T) {
	checkRewards(t, fakeBackend())
}

func TestPostgresRewardsStayWithinCapsAndMatchTheirReleaseEvents(t *testing.T) {
	b := postgresBackend(t)
	limitRapid(t, 60, 30)
	checkRewards(t, b)
}
