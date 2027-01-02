package store_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func skuListing(id, seller string, skus ...string) store.Listing {
	l := store.Listing{ID: id, Title: id, Currency: "VND", Price: 1, Status: store.StatusDraft, SellerID: seller}
	for i, sku := range skus {
		l.Variants = append(l.Variants, store.Variant{ID: id + "-v" + string(rune('a'+i)), Name: "n", SKU: sku, Price: 1})
	}
	return l
}

func TestSKUIsUniquePerSeller(t *testing.T) {
	ctx := t.Context()
	repo, pool := newPGRepo(ctx, t)
	storetest.SeedShops(t, pool, "s-1", "s-2")
	first, err := repo.Create(ctx, skuListing("l-1", "s-1", "A", "B", ""))
	if err != nil {
		t.Fatal(err)
	}
	var taken *store.SKUTakenError
	if _, err := repo.Create(ctx, skuListing("l-2", "s-1", "A")); !errors.As(err, &taken) || taken.SKU != "A" {
		t.Fatalf("same seller, same sku = %v, want SKUTakenError A", err)
	}
	if _, err := repo.Create(ctx, skuListing("l-3", "s-2", "A")); err != nil {
		t.Fatalf("another seller: %v", err)
	}
	if _, err := repo.Create(ctx, skuListing("l-4", "s-1", "", "")); err != nil {
		t.Fatalf("empty skus: %v", err)
	}
	first.Variants[0].SKU, first.Variants[1].SKU = "B", "A"
	swapped, err := repo.Update(ctx, first)
	if err != nil {
		t.Fatalf("swap two skus: %v", err)
	}
	if swapped.Variants[0].SKU != "B" || swapped.Variants[1].SKU != "A" {
		t.Fatalf("after swap = %q %q", swapped.Variants[0].SKU, swapped.Variants[1].SKU)
	}
}

func TestUnknownCategoryIsRefused(t *testing.T) {
	ctx := t.Context()
	repo, pool := newPGRepo(ctx, t)
	storetest.SeedShops(t, pool, "s-1")
	l := skuListing("l-1", "s-1")
	l.CategoryID = "cat-nope"
	if _, err := repo.Create(ctx, l); !errors.Is(err, store.ErrCategoryUnknown) {
		t.Fatalf("create = %v, want ErrCategoryUnknown", err)
	}
	l.CategoryID = "cat-books"
	stored, err := repo.Create(ctx, l)
	if err != nil {
		t.Fatal(err)
	}
	stored.CategoryID = "cat-nope"
	if _, err := repo.Update(ctx, stored); !errors.Is(err, store.ErrCategoryUnknown) {
		t.Fatalf("update = %v, want ErrCategoryUnknown", err)
	}
}

func checkedWords(t *testing.T, def string) []string {
	t.Helper()
	var out []string
	for _, m := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(def, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func enumWords(values protoreflect.EnumValueDescriptors, prefix string) []string {
	var out []string
	for i := 1; i < values.Len(); i++ {
		out = append(out, strings.ToLower(strings.TrimPrefix(string(values.Get(i).Name()), prefix)))
	}
	return out
}

func TestCodeChecksListTheGoCodes(t *testing.T) {
	ctx := t.Context()
	pool := openPool(ctx, t, testkit.MigratedDB(t).Owner)
	statuses := []string{"draft", "published", "rejected", "pending_review", "banned", "held"}
	for name, want := range map[string][]string{
		"listings_status_check":            statuses,
		"listings_held_prior_status_check": statuses,
		"listings_moderation_reason_check": append([]string{""}, enumWords(listingv1.ModerationReason(0).Descriptor().Values(), "MODERATION_REASON_")...),
		"shops_copy_status_check":          enumWords(shopv1.ShopStatus(0).Descriptor().Values(), "SHOP_STATUS_"),
	} {
		var def string
		if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, name).Scan(&def); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want = slices.Clone(want)
		slices.Sort(want)
		if got := checkedWords(t, def); !slices.Equal(got, want) {
			t.Errorf("%s lists %q, want %q", name, got, want)
		}
	}
}

func TestMigrationCleansRowsBeforeTheChecks(t *testing.T) {
	ctx := t.Context()
	pool := openPool(ctx, t, testkit.MigratedDB(t).Owner)
	runMigrationFile(t, pool, "0007_listing_limits.down.sql")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO listings (id, title, description, price, currency, status, seller_id, category_id, shop_id)
		VALUES ('l-1', $1, $2, 1, 'USD', 'draft', 's-1', 'cat-nope', 'sh'), ('l-2', '   ', '', 1, 'VND', 'draft', 's-1', 'cat-books', 'sh')`,
		"  "+strings.Repeat("ă", 250), strings.Repeat("ă", 6000))
	exec(`INSERT INTO listing_variants (id, listing_id, name, sku, image_url) VALUES
		('v-1', 'l-1', 'n', ' A ', 'https://x/y.png'), ('v-2', 'l-2', 'n', 'A', ''), ('v-3', 'l-2', 'n', 'a b', '')`)
	exec(`INSERT INTO bundles (id, seller_id, title, shop_id) VALUES ('b-1', 's-1', $1, 'sh'), ('b-2', 's-1', ' ', 'sh')`, strings.Repeat("ă", 150))
	runMigrationFile(t, pool, "0007_listing_limits.up.sql")

	var got string
	if err := pool.QueryRow(ctx, `SELECT concat_ws('|',
		(SELECT string_agg(concat_ws(',', char_length(title), char_length(description), currency, category_id), ';' ORDER BY id) FROM listings),
		(SELECT string_agg(concat_ws(',', sku, image_url, seller_id), ';' ORDER BY id) FROM listing_variants),
		(SELECT string_agg(char_length(title)::text, ';' ORDER BY id) FROM bundles))`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	const want = "200,5000,VND,;3,0,VND,cat-books|A,,s-1;,,s-1;,,s-1|120;5"
	if got != want {
		t.Fatalf("after the migration = %s, want %s", got, want)
	}
}

func TestAttributesAreStoredAndTheBrandIsKnown(t *testing.T) {
	ctx := t.Context()
	repo, pool := newPGRepo(ctx, t)
	storetest.SeedShops(t, pool, "s-1")
	l := skuListing("l-1", "s-1")
	l.BrandCode = "NOPE"
	if _, err := repo.Create(ctx, l); !errors.Is(err, store.ErrBrandUnknown) {
		t.Fatalf("create = %v, want ErrBrandUnknown", err)
	}
	l.BrandCode, l.BrandOther, l.OriginCountry, l.WeightGrams = "SAMSUNG", "x", "VN", 10
	stored, err := repo.Create(ctx, l)
	if err != nil {
		t.Fatal(err)
	}
	if stored.BrandCode != "SAMSUNG" || stored.BrandOther != "x" || stored.OriginCountry != "VN" || stored.WeightGrams != 10 {
		t.Fatalf("stored %+v", stored)
	}
	stored.BrandCode = "NOPE"
	if _, err := repo.Update(ctx, stored); !errors.Is(err, store.ErrBrandUnknown) {
		t.Fatalf("update = %v, want ErrBrandUnknown", err)
	}
	stored.BrandCode, stored.BrandOther, stored.OriginCountry, stored.WeightGrams = "", "", "", 0
	cleared, err := repo.Update(ctx, stored)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.BrandCode != "" || cleared.OriginCountry != "" || cleared.WeightGrams != 0 {
		t.Fatalf("cleared %+v", cleared)
	}
}

func TestBrandsAreSeeded(t *testing.T) {
	ctx := t.Context()
	pool := openPool(ctx, t, testkit.MigratedDB(t).Owner)
	var n, none int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE code = 'NO_BRAND') FROM brands`).Scan(&n, &none); err != nil {
		t.Fatal(err)
	}
	if n < 61 || none != 1 {
		t.Errorf("brands = %d with %d NO_BRAND, want at least 61 and one", n, none)
	}
	brands, err := store.NewPostgresBrandRepository(pool).List(ctx)
	if err != nil || len(brands) != n {
		t.Fatalf("list = %d brands, %v, want %d", len(brands), err, n)
	}
	var def string
	if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'listings_origin_check'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	want := append([]string{""}, strings.Fields(listing.CountryCodes)...)
	slices.Sort(want)
	if got := checkedWords(t, def); !slices.Equal(got, want) {
		t.Errorf("listings_origin_check lists %d codes, want the %d of the Go list", len(got), len(want))
	}
}
