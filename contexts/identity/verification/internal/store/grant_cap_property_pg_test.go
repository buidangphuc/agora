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

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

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

type issuedGrant struct {
	key, user string
	expires   time.Time
	used      bool
}

func TestGrantCapCountsExactlyTheGrantsThatSubmitAccepts_Property(t *testing.T) {
	limitRapid(t, 60, 30)
	ctx := context.Background()
	repo := store.NewPostgresKycRepo(migratedPool(t))
	run, submissions := 0, 0

	rapid.Check(t, func(t *rapid.T) {
		run++
		users := []string{fmt.Sprintf("u-%d-a", run), fmt.Sprintf("u-%d-b", run)}
		limit := rapid.IntRange(1, 3).Draw(t, "limit")
		now := t0
		var issued []*issuedGrant
		open := func(g *issuedGrant) bool { return !g.used && now.Before(g.expires) }
		pick := func(t *rapid.T) *issuedGrant {
			if len(issued) == 0 {
				t.Skip("no grant yet")
			}
			return rapid.SampledFrom(issued).Draw(t, "grant")
		}
		create := func(t *rapid.T) {
			user := rapid.SampledFrom(users).Draw(t, "user")
			ttl := time.Duration(rapid.IntRange(1, 3).Draw(t, "ttl")) * 5 * time.Minute
			g := &issuedGrant{key: fmt.Sprintf("kyc/%s/%d", user, len(issued)), user: user, expires: now.Add(ttl)}
			before := 0
			for _, have := range issued {
				if have.user == user && open(have) {
					before++
				}
			}
			err := repo.CreateGrant(ctx, &store.Grant{
				ObjectKey: g.key, UserID: user, ContentType: "image/jpeg", SizeBytes: 100, IssuedAt: now, ExpiresAt: g.expires,
			}, limit, now)
			switch {
			case before >= limit:
				if !errors.Is(err, store.ErrGrantCapReached) {
					t.Fatalf("grant with %d of %d open = %v, want ErrGrantCapReached", before, limit, err)
				}
			case err != nil:
				t.Fatalf("grant with %d of %d open = %v, want success", before, limit, err)
			default:
				issued = append(issued, g)
			}
		}

		t.Repeat(map[string]func(*rapid.T){
			"create":       create,
			"create again": create,
			"submit": func(t *rapid.T) {
				g := pick(t)
				submissions++
				_, err := repo.SubmitWithDocuments(ctx, &store.Submission{
					ID: fmt.Sprintf("kyc_p%d", submissions), UserID: g.user, DocType: "national_id", Status: store.StatusPending,
				}, []string{g.key}, now, okVerify)
				switch {
				case open(g):
					if err != nil {
						t.Fatalf("submit of an open grant: %v", err)
					}
					g.used = true
				case g.used:
					if !errors.Is(err, store.ErrGrantInvalid) {
						t.Fatalf("submit of a used grant = %v, want ErrGrantInvalid", err)
					}
				default:
					if !errors.Is(err, store.ErrGrantExpired) {
						t.Fatalf("submit of an expired grant = %v, want ErrGrantExpired", err)
					}
				}
			},
			"move to an expiry instant": func(t *rapid.T) {
				var ahead []time.Time
				for _, g := range issued {
					if now.Before(g.expires) {
						ahead = append(ahead, g.expires)
					}
				}
				if len(ahead) == 0 {
					t.Skip("no expiry ahead")
				}
				now = rapid.SampledFrom(ahead).Draw(t, "expiry").Add(-time.Duration(rapid.IntRange(0, 1).Draw(t, "before")) * time.Microsecond)
			},
		})
	})
}
