package store

import (
	"context"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

func TestTheStaffListUsesItsIndexes(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, err := postgres.Open(ctx, config.Postgres{URL: db.App, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `
		INSERT INTO shops (shop_id, owner_id, name, slug, closed_by_owner, suspended, suspend_reason_code, province_code, ward_code, version, created_at, updated_at)
		SELECT 'id-' || i, 'owner-' || i, 'Cua hang ' || i, 'slug-' || i, i % 3 = 0, i % 5 = 0, CASE WHEN i % 5 = 0 THEN 'fraud' ELSE '' END, 1, '00004', 1,
			now() - i * interval '1 second', now()
		FROM generate_series(1, 3000) AS i`); err != nil {
		t.Fatal(err)
	}
	owner, err := postgres.Open(ctx, config.Postgres{URL: db.Owner, MaxConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err := owner.Exec(ctx, `ANALYZE shops`); err != nil {
		t.Fatal(err)
	}

	plan := func(f StaffFilter) string {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
			t.Fatal(err)
		}
		q, args := staffQuery(f)
		rows, err := tx.Query(ctx, "EXPLAIN "+q, args...)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			b.WriteString(line + "\n")
		}
		return b.String()
	}

	for name, c := range map[string]struct {
		f     StaffFilter
		index []string
	}{
		"name":   {StaffFilter{Query: "Cua hang 2999", Limit: 20}, []string{"shops_name_prefix", "shops_slug_key"}},
		"owner":  {StaffFilter{OwnerID: "owner-7", Limit: 20}, []string{"shops_one_per_owner"}},
		"status": {StaffFilter{Status: shop.StatusSuspended, Limit: 20}, []string{"shops_newest"}},
		"all":    {StaffFilter{Limit: 20}, []string{"shops_newest"}},
		"page":   {StaffFilter{Limit: 20, After: &Cursor{ID: "id-5"}}, []string{"shops_newest"}},
	} {
		got := plan(c.f)
		for _, index := range c.index {
			if !strings.Contains(got, index) {
				t.Errorf("%s does not use %s:\n%s", name, index, got)
			}
		}
	}

	s := NewPostgres(pool)
	first, err := s.ListForStaff(ctx, StaffFilter{Status: shop.StatusSuspended, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].ID != "id-5" || first[1].ID != "id-10" {
		t.Fatalf("first page = %+v", first)
	}
	next, err := s.ListForStaff(ctx, StaffFilter{Status: shop.StatusSuspended, Limit: 1, After: &Cursor{CreatedAt: first[1].CreatedAt, ID: first[1].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 1 || next[0].ID != "id-15" {
		t.Fatalf("next page = %+v", next)
	}
	for q, want := range map[string]int{"cua HANG 299": 11, "SLUG-42": 1, "slug-4_": 0, "%": 0} {
		got, err := s.ListForStaff(ctx, StaffFilter{Query: q, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("query %q gives %d rows, want %d", q, len(got), want)
		}
	}
	for status, id := range map[shop.Status]string{shop.StatusClosed: "id-3", shop.StatusActive: "id-1"} {
		got, err := s.ListForStaff(ctx, StaffFilter{Status: status, Limit: 1})
		if err != nil || len(got) != 1 || got[0].ID != id {
			t.Errorf("status %v = %+v, %v, want %s", status, got, err, id)
		}
	}
}
