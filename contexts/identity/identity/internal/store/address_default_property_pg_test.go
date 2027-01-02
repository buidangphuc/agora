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

	"github.com/jackc/pgx/v5/pgxpool"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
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

type addressBook struct {
	ids       []string
	defaultID string
}

func seedPropertyUsers(ctx context.Context, t *rapid.T, pool *pgxpool.Pool, users []string) {
	for _, u := range users {
		if _, err := pool.Exec(ctx, `INSERT INTO users (id, phone, password_hash) VALUES ($1, $1, 'x')`, u); err != nil {
			t.Fatalf("seed user: %v", err)
		}
	}
}

func storedAddresses(ctx context.Context, t *rapid.T, pool *pgxpool.Pool, user string) (ids, defaults []string) {
	rows, err := pool.Query(ctx, `SELECT id, is_default FROM user_addresses WHERE user_id = $1 ORDER BY id`, user)
	if err != nil {
		t.Fatalf("read addresses: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var isDefault bool
		if err := rows.Scan(&id, &isDefault); err != nil {
			t.Fatalf("scan address: %v", err)
		}
		ids = append(ids, id)
		if isDefault {
			defaults = append(defaults, id)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read addresses: %v", err)
	}
	return ids, defaults
}

func TestUserNeverHasMoreThanOneDefaultAddress_Property(t *testing.T) {
	limitRapid(t, 60, 20)
	ctx := context.Background()
	pool := latestPool(t)
	repo := store.NewPostgresAddressRepository(pool)
	run := 0

	rapid.Check(t, func(t *rapid.T) {
		run++
		users := []string{fmt.Sprintf("u-def-%d-a", run), fmt.Sprintf("u-def-%d-b", run)}
		seedPropertyUsers(ctx, t, pool, users)
		books := map[string]*addressBook{users[0]: {}, users[1]: {}}
		owner := rapid.SampledFrom(users)
		pick := func(t *rapid.T) (string, *addressBook, string) {
			var owners []string
			for _, u := range users {
				if len(books[u].ids) > 0 {
					owners = append(owners, u)
				}
			}
			if len(owners) == 0 {
				t.Skip("no address yet")
			}
			u := rapid.SampledFrom(owners).Draw(t, "owner")
			return u, books[u], rapid.SampledFrom(books[u].ids).Draw(t, "address")
		}
		body := func(id, user string, isDefault bool) store.Address {
			return store.Address{ID: id, UserID: user, RecipientName: "R", Phone: "+84901234567", Street: "1 Le Duan", Province: 79, WardCode: "26740", IsDefault: isDefault}
		}

		create := func(t *rapid.T) {
			u := owner.Draw(t, "user")
			isDefault := rapid.Bool().Draw(t, "default")
			got, err := repo.Create(ctx, body("", u, isDefault))
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if b := books[u]; isDefault || len(b.ids) == 0 {
				b.defaultID = got.ID
			}
			books[u].ids = append(books[u].ids, got.ID)
		}

		t.Repeat(map[string]func(*rapid.T){
			"create":       create,
			"create again": create,
			"update": func(t *rapid.T) {
				u, b, id := pick(t)
				isDefault := rapid.Bool().Draw(t, "default")
				if _, err := repo.Update(ctx, body(id, u, isDefault)); err != nil {
					t.Fatalf("update: %v", err)
				}
				switch {
				case isDefault:
					b.defaultID = id
				case b.defaultID == id:
					b.defaultID = ""
				}
			},
			"set default": func(t *rapid.T) {
				u, b, id := pick(t)
				if _, err := repo.SetDefault(ctx, id, u); err != nil {
					t.Fatalf("set default: %v", err)
				}
				b.defaultID = id
			},
			"delete": func(t *rapid.T) {
				u, b, id := pick(t)
				if err := repo.Delete(ctx, id, u); err != nil {
					t.Fatalf("delete: %v", err)
				}
				b.ids = slices.DeleteFunc(b.ids, func(have string) bool { return have == id })
				if b.defaultID == id {
					b.defaultID = ""
				}
				if _, err := repo.SetDefault(ctx, id, u); !errors.Is(err, store.ErrAddressNotFound) {
					t.Fatalf("set default on a deleted address = %v, want ErrAddressNotFound", err)
				}
			},
			"": func(t *rapid.T) {
				for _, u := range slices.Sorted(maps.Keys(books)) {
					b := books[u]
					ids, defaults := storedAddresses(ctx, t, pool, u)
					if want := slices.Sorted(slices.Values(b.ids)); !slices.Equal(ids, want) {
						t.Fatalf("%s holds addresses %v, want %v", u, ids, want)
					}
					if len(defaults) > 1 {
						t.Fatalf("%s has %d default addresses, want at most 1", u, len(defaults))
					}
					var want []string
					if b.defaultID != "" {
						want = []string{b.defaultID}
					}
					if !slices.Equal(defaults, want) {
						t.Fatalf("%s default = %v, want %v", u, defaults, want)
					}
				}
			},
		})
	})
}
