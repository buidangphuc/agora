package store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

type mintedCode struct {
	code, user string
	expires    time.Time
	redeemed   bool
}

func TestHandoffCapCountsExactlyTheCodesThatRedeemAccepts_Property(t *testing.T) {
	limitRapid(t, 30, 30)
	ctx := context.Background()
	pool := latestPool(t)
	repo := store.NewPostgresHandoffRepository(pool)
	run := 0

	rapid.Check(t, func(t *rapid.T) {
		run++
		users := []string{fmt.Sprintf("u-cap-%d-a", run), fmt.Sprintf("u-cap-%d-b", run)}
		seedPropertyUsers(ctx, t, pool, users)
		limit := rapid.IntRange(1, 3).Draw(t, "limit")
		now := handoffNow
		var minted []*mintedCode
		usable := func(c *mintedCode) bool { return !c.redeemed && !now.After(c.expires) }
		usableOf := func(user string) int {
			n := 0
			for _, c := range minted {
				if c.user == user && usable(c) {
					n++
				}
			}
			return n
		}
		pick := func(t *rapid.T) *mintedCode {
			if len(minted) == 0 {
				t.Skip("no code yet")
			}
			return rapid.SampledFrom(minted).Draw(t, "code")
		}
		mint := func(t *rapid.T) {
			user := rapid.SampledFrom(users).Draw(t, "user")
			ttl := time.Duration(rapid.IntRange(1, 3).Draw(t, "ttl")) * 20 * time.Second
			c := &mintedCode{code: fmt.Sprintf("p-%d-%d", run, len(minted)), user: user, expires: now.Add(ttl)}
			before := usableOf(user)
			err := repo.InsertHandoffCode(ctx, newCode(c.code, user, handoffSeller, c.expires), limit, now, nil)
			switch {
			case before >= limit:
				if !errors.Is(err, store.ErrHandoffCapReached) {
					t.Fatalf("mint with %d of %d codes still redeemable = %v, want ErrHandoffCapReached", before, limit, err)
				}
			case err != nil:
				t.Fatalf("mint with %d of %d codes redeemable = %v, want success", before, limit, err)
			default:
				minted = append(minted, c)
			}
		}

		t.Repeat(map[string]func(*rapid.T){
			"mint":       mint,
			"mint again": mint,
			"redeem": func(t *rapid.T) {
				c := pick(t)
				_, err := repo.RedeemHandoffCode(ctx, hashOf(c.code), handoffSeller, now, nil)
				if usable(c) {
					if err != nil {
						t.Fatalf("redeem of a live code: %v", err)
					}
					c.redeemed = true
				} else if !errors.Is(err, store.ErrHandoffInvalid) {
					t.Fatalf("redeem of a dead code = %v, want ErrHandoffInvalid", err)
				}
			},
			"move to an expiry instant": func(t *rapid.T) {
				var ahead []time.Time
				for _, c := range minted {
					if !c.expires.Before(now) {
						ahead = append(ahead, c.expires)
					}
				}
				if len(ahead) == 0 {
					t.Skip("no expiry ahead")
				}
				now = rapid.SampledFrom(ahead).Draw(t, "expiry").Add(time.Duration(rapid.IntRange(0, 1).Draw(t, "past")) * time.Microsecond)
			},
			"": func(t *rapid.T) {
				for _, u := range users {
					want := usableOf(u)
					if want > limit {
						t.Fatalf("%d codes are redeemable, over the limit %d", want, limit)
					}
					got, err := repo.CountLiveHandoffCodes(ctx, u, now)
					if err != nil || got != want {
						t.Fatalf("live codes = %d (%v), want the %d redeemable ones", got, err, want)
					}
				}
				for _, c := range minted {
					_, err := repo.PeekHandoffCode(ctx, hashOf(c.code), handoffSeller, now)
					if usable(c) != (err == nil) {
						t.Fatalf("peek = %v, want usable = %t", err, usable(c))
					}
				}
			},
		})
	})
}
