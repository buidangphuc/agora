package rpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/screen"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	aiv1 "github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func requireRefusal(t *testing.T, err error, code codes.Code, reason string, meta map[string]string) {
	t.Helper()
	st, _ := status.FromError(err)
	if st.Code() != code {
		t.Fatalf("code = %v (%v), want %v", st.Code(), err, code)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetReason() != reason || info.GetDomain() != "listing" {
				t.Fatalf("reason = %s/%s, want listing/%s", info.GetDomain(), info.GetReason(), reason)
			}
			for k, v := range meta {
				if info.GetMetadata()[k] != v {
					t.Fatalf("metadata[%s] = %q, want %q", k, info.GetMetadata()[k], v)
				}
			}
			return
		}
	}
	t.Fatalf("%v has no ErrorInfo, want %s", err, reason)
}

func newCausesHandler(t *testing.T, seed ...store.Listing) (*rpc.ListingHandler, *storetest.InMemoryListingRepository) {
	t.Helper()
	repo := storetest.NewInMemoryListingRepository(seed...)
	kw, err := screen.New("")
	if err != nil {
		t.Fatal(err)
	}
	shops := (*listing.ShopLinker)(nil)
	svc := listing.NewListingServiceWithOutbox(repo, storetest.NewInMemoryTxWriter(repo)).WithScreener(kw, nil).WithShopLinker(shops)
	bundles := listing.NewBundleService(storetest.NewInMemoryBundleRepository(), repo).WithScreener(kw, nil)
	return rpc.NewListingHandler(svc, nil, nil).WithBundles(bundles), repo
}

func draft() *listingv1.Listing {
	return &listingv1.Listing{Title: "Ao thun", Currency: "VND", Price: 100, Stock: 1}
}

func colorVariant(sku, custom, image string) *listingv1.Variant {
	return &listingv1.Variant{
		Sku: sku, Price: 100, Stock: 1, ImageUrl: image,
		Options: []*listingv1.VariantOption{{
			Group:  listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_COLOR,
			Choice: &listingv1.VariantOption_CustomText{CustomText: custom},
		}},
	}
}

func TestCreateRefusalsNameTheirCause(t *testing.T) {
	cases := map[string]struct {
		change func(*listingv1.Listing)
		reason string
		meta   map[string]string
	}{
		"blank title":      {func(l *listingv1.Listing) { l.Title = "  " }, "TITLE_LENGTH", map[string]string{"max": "200"}},
		"long title":       {func(l *listingv1.Listing) { l.Title = strings.Repeat("ă", 201) }, "TITLE_LENGTH", map[string]string{"max": "200"}},
		"long description": {func(l *listingv1.Listing) { l.Description = strings.Repeat("ă", 5001) }, "DESCRIPTION_TOO_LONG", map[string]string{"max": "5000"}},
		"currency":         {func(l *listingv1.Listing) { l.Currency = "USD" }, "CURRENCY_NOT_SUPPORTED", map[string]string{"currency": "VND"}},
		"price":            {func(l *listingv1.Listing) { l.Price = 0 }, "PRICE_OUT_OF_RANGE", map[string]string{"min": "1", "max": "1000000000000"}},
		"sku characters": {
			func(l *listingv1.Listing) { l.Variants = []*listingv1.Variant{colorVariant("a b", "do", "")} }, "SKU_INVALID",
			map[string]string{"max": "64"},
		},
		"sku length": {func(l *listingv1.Listing) {
			l.Variants = []*listingv1.Variant{colorVariant(strings.Repeat("a", 65), "do", "")}
		}, "SKU_INVALID", nil},
		"sku repeated": {func(l *listingv1.Listing) {
			l.Variants = []*listingv1.Variant{colorVariant("A1", "do", ""), colorVariant(" A1 ", "xanh", "")}
		}, "SKU_TAKEN", map[string]string{"sku": "A1"}},
		"custom text": {func(l *listingv1.Listing) {
			l.Variants = []*listingv1.Variant{colorVariant("", strings.Repeat("a", 51), "")}
		}, "VARIANT_TEXT_INVALID", map[string]string{"max": "50"}},
		"variant image": {func(l *listingv1.Listing) {
			l.Variants = []*listingv1.Variant{colorVariant("", "do", "https://evil.example/x.png")}
		}, "VARIANT_IMAGE_INVALID", nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h, _ := newCausesHandler(t)
			l := draft()
			tc.change(l)
			_, err := h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: l})
			code := codes.InvalidArgument
			if tc.reason == "SKU_TAKEN" {
				code = codes.AlreadyExists
			}
			requireRefusal(t, err, code, tc.reason, tc.meta)
		})
	}
}

func TestCreateStoresTrimmedTextAndVND(t *testing.T) {
	h, _ := newCausesHandler(t)
	l := draft()
	l.Title, l.Currency = "  Ao thun  ", ""
	l.Variants = []*listingv1.Variant{colorVariant(" A1 ", "do", "0f8fad5b-d9cb-469f-a165-70867728950e.png")}
	res, err := h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: l})
	if err != nil {
		t.Fatal(err)
	}
	got := res.GetListing()
	if got.GetTitle() != "Ao thun" || got.GetCurrency() != "VND" || got.GetVariants()[0].GetSku() != "A1" {
		t.Fatalf("stored = %q %q %q", got.GetTitle(), got.GetCurrency(), got.GetVariants()[0].GetSku())
	}
}

func TestLockedListingNamesItsCause(t *testing.T) {
	h, _ := newCausesHandler(t, store.Listing{ID: "L-1", Title: "orig", Currency: "VND", Price: 100, Status: store.StatusBanned, SellerID: "seller-a"})
	l := draft()
	l.Id = "L-1"
	_, err := h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: l})
	requireRefusal(t, err, codes.FailedPrecondition, "LISTING_LOCKED", nil)
}

func TestScreenReadsCustomTextAndSKU(t *testing.T) {
	kw, err := screen.New("")
	if err != nil {
		t.Fatal(err)
	}
	term := kw.Terms()[0]
	for name, variant := range map[string]*listingv1.Variant{
		"custom text": colorVariant("", term, ""),
		"sku":         colorVariant("thuoc-la", "do", ""),
	} {
		t.Run(name, func(t *testing.T) {
			h, repo := newCausesHandler(t, store.Listing{ID: "L-1", Title: "Ao thun", Currency: "VND", Price: 100, Status: store.StatusPublished, SellerID: "seller-a"})
			l := draft()
			l.Id = "L-1"
			l.Variants = []*listingv1.Variant{variant}
			if _, err := h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: l}); err != nil {
				t.Fatal(err)
			}
			got, _ := repo.Get(context.Background(), "L-1")
			if got.Status != store.StatusPendingReview || len(got.ScreenFlags) == 0 {
				t.Fatalf("status = %q flags %v, want pending_review with a flag", got.Status, got.ScreenFlags)
			}
		})
	}
}

func TestBundleRefusalsNameTheirCause(t *testing.T) {
	kw, err := screen.New("")
	if err != nil {
		t.Fatal(err)
	}
	seed := []store.Listing{{ID: "l1", SellerID: "seller_a", Price: 100}, {ID: "l2", SellerID: "seller_a", Price: 100}}
	cases := map[string]struct {
		title  string
		ids    []string
		price  int64
		reason string
		meta   map[string]string
	}{
		"blank title":  {"   ", []string{"l1", "l2"}, 150, "BUNDLE_TITLE_LENGTH", map[string]string{"max": "120"}},
		"long title":   {strings.Repeat("ă", 121), []string{"l1", "l2"}, 150, "BUNDLE_TITLE_LENGTH", map[string]string{"max": "120"}},
		"listed term":  {kw.Terms()[0], []string{"l1", "l2"}, 150, "BUNDLE_TITLE_REFUSED", nil},
		"one listing":  {"Combo", []string{"l1"}, 150, "BUNDLE_LISTING_COUNT", map[string]string{"min": "2", "max": "10"}},
		"repeated":     {"Combo", []string{"l1", "l1"}, 150, "BUNDLE_LISTING_REPEATED", nil},
		"price at sum": {"Combo", []string{"l1", "l2"}, 200, "BUNDLE_PRICE_OUT_OF_RANGE", map[string]string{"below": "200"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h, _ := newCausesHandler(t, seed...)
			_, err := h.CreateBundle(sellerCtx("seller_a"), &listingv1.CreateBundleRequest{Title: tc.title, ListingIds: tc.ids, BundlePrice: tc.price})
			requireRefusal(t, err, codes.InvalidArgument, tc.reason, tc.meta)
		})
	}
}

func TestRemovedReservedVariantNamesItsCause(t *testing.T) {
	requireRefusal(t, getListingErr(t, store.ErrVariantReserved), codes.FailedPrecondition, "VARIANT_RESERVED", nil)
}

func TestStockBelowZeroNamesItsCause(t *testing.T) {
	requireRefusal(t, getListingErr(t, store.ErrStockBelowZero), codes.FailedPrecondition, "STOCK_BELOW_ZERO", nil)
}

func TestUnknownCategoryNamesItsCause(t *testing.T) {
	requireRefusal(t, getListingErr(t, store.ErrCategoryUnknown), codes.InvalidArgument, "CATEGORY_UNKNOWN", nil)
}

func TestAttributeRefusalsNameTheirCause(t *testing.T) {
	cases := map[string]struct {
		change func(*listingv1.Listing)
		reason string
		meta   map[string]string
	}{
		"long brand text": {func(l *listingv1.Listing) { l.BrandOther = strings.Repeat("ă", 51) }, "BRAND_OTHER_TOO_LONG", map[string]string{"max": "50"}},
		"origin unknown":  {func(l *listingv1.Listing) { l.OriginCountry = "ZZ" }, "ORIGIN_COUNTRY_INVALID", nil},
		"origin case":     {func(l *listingv1.Listing) { l.OriginCountry = "vn" }, "ORIGIN_COUNTRY_INVALID", nil},
		"weight negative": {func(l *listingv1.Listing) { l.WeightGrams = -1 }, "WEIGHT_OUT_OF_RANGE", map[string]string{"min": "1", "max": "1000000"}},
		"weight heavy":    {func(l *listingv1.Listing) { l.WeightGrams = 1_000_001 }, "WEIGHT_OUT_OF_RANGE", nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h, _ := newCausesHandler(t)
			l := draft()
			tc.change(l)
			_, err := h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: l})
			requireRefusal(t, err, codes.InvalidArgument, tc.reason, tc.meta)
		})
	}
}

func TestUnknownBrandNamesItsCause(t *testing.T) {
	requireRefusal(t, getListingErr(t, store.ErrBrandUnknown), codes.InvalidArgument, "BRAND_UNKNOWN", nil)
}

func TestCreateKeepsTheAttributes(t *testing.T) {
	h, _ := newCausesHandler(t)
	l := draft()
	l.BrandCode, l.BrandOther, l.OriginCountry, l.WeightGrams = "NO_BRAND", " Xuong may A ", "VN", 250
	got, err := h.CreateListing(ownerCtx(), &listingv1.CreateListingRequest{Listing: l})
	if err != nil {
		t.Fatal(err)
	}
	c := got.GetListing()
	if c.GetBrandCode() != "NO_BRAND" || c.GetBrandOther() != "Xuong may A" || c.GetOriginCountry() != "VN" || c.GetWeightGrams() != 250 {
		t.Fatalf("stored %q %q %q %d", c.GetBrandCode(), c.GetBrandOther(), c.GetOriginCountry(), c.GetWeightGrams())
	}
}

func TestScreenReadsTheBrandText(t *testing.T) {
	kw, err := screen.New("")
	if err != nil {
		t.Fatal(err)
	}
	h, repo := newCausesHandler(t, store.Listing{ID: "L-1", Title: "Ao thun", Currency: "VND", Price: 100, Status: store.StatusPublished, SellerID: "seller-a"})
	l := draft()
	l.Id, l.BrandOther = "L-1", kw.Terms()[0]
	if _, err := h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: l}); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.Get(context.Background(), "L-1")
	if got.Status != store.StatusPendingReview || len(got.ScreenFlags) == 0 {
		t.Fatalf("status = %q flags %v, want pending_review with a flag", got.Status, got.ScreenFlags)
	}
}

type recordingAI struct{ got []screen.ScreenInput }

func (r *recordingAI) ScreenListing(_ context.Context, in screen.ScreenInput) (*aiv1.ScreenListingResponse, error) {
	r.got = append(r.got, in)
	return &aiv1.ScreenListingResponse{Verdict: aiv1.ScreenVerdict_SCREEN_VERDICT_ALLOW}, nil
}

func TestAIReadsTheExtraTextsBeforeTheDescription(t *testing.T) {
	cases := map[string]struct {
		variants int
		want     store.ListingStatus
	}{
		"fits":     {2, store.StatusPublished},
		"too long": {40, store.StatusPendingReview},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := storetest.NewInMemoryListingRepository(store.Listing{ID: "L-1", Title: "Ao thun", Currency: "VND", Price: 100, Status: store.StatusPublished, SellerID: "seller-a"})
			ai := &recordingAI{}
			kw, err := screen.New("")
			if err != nil {
				t.Fatal(err)
			}
			svc := listing.NewListingServiceWithOutbox(repo, storetest.NewInMemoryTxWriter(repo)).WithScreener(kw, ai)
			l := draft()
			l.Id, l.Description = "L-1", strings.Repeat("a", 5000)
			for i := range tc.variants {
				l.Variants = append(l.Variants, colorVariant(fmt.Sprintf("%s%02d", strings.Repeat("s", 62), i), strings.Repeat("c", 50), ""))
			}
			if _, err := rpc.NewListingHandler(svc, nil, nil).UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: l}); err != nil {
				t.Fatal(err)
			}
			got, _ := repo.Get(context.Background(), "L-1")
			if got.Status != tc.want {
				t.Fatalf("status = %q, want %q", got.Status, tc.want)
			}
			for _, in := range ai.got {
				if !strings.HasPrefix(in.Description, strings.Repeat("c", 50)) {
					t.Fatalf("description starts with %.20q, want the variant texts first", in.Description)
				}
			}
			if tc.want == store.StatusPublished && len(ai.got) != 1 {
				t.Fatalf("ai calls = %d, want 1", len(ai.got))
			}
		})
	}
}
