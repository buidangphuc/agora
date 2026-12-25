package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const (
	colorGroup = listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_COLOR
	sizeGroup  = listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_SIZE
)

func listedOption(g listingv1.VariantOptionGroup, slug string) *listingv1.VariantOption {
	return &listingv1.VariantOption{Group: g, Choice: &listingv1.VariantOption_Value{Value: slug}}
}

func customOption(g listingv1.VariantOptionGroup, text string) *listingv1.VariantOption {
	return &listingv1.VariantOption{Group: g, Choice: &listingv1.VariantOption_CustomText{CustomText: text}}
}

func named(name string) []*listingv1.VariantOption {
	return []*listingv1.VariantOption{customOption(sizeGroup, name)}
}

func optionListing(category string, options ...*listingv1.VariantOption) *listingv1.Listing {
	l := okListing()
	l.CategoryId = category
	l.Variants = []*listingv1.Variant{{Name: "abc", Price: 100, Stock: 1, Options: options}}
	return l
}

func TestVariantOptionsNameTheVariant(t *testing.T) {
	for _, tc := range []struct {
		name, category, want string
		sent, stored         []*listingv1.VariantOption
	}{
		{
			"listed values in the order of the groups", "cat-fashion", "Đỏ / L",
			[]*listingv1.VariantOption{listedOption(sizeGroup, "l"), listedOption(colorGroup, "do")},
			[]*listingv1.VariantOption{listedOption(colorGroup, "do"), listedOption(sizeGroup, "l")},
		},
		{
			"a trimmed custom text", "cat-electronics", "Đen / 256GB",
			[]*listingv1.VariantOption{listedOption(colorGroup, "den"), customOption(sizeGroup, " 256GB ")},
			[]*listingv1.VariantOption{listedOption(colorGroup, "den"), customOption(sizeGroup, "256GB")},
		},
		{
			"50 characters without a category", "", strings.Repeat("đ", 50),
			[]*listingv1.VariantOption{customOption(colorGroup, strings.Repeat("đ", 50))},
			[]*listingv1.VariantOption{customOption(colorGroup, strings.Repeat("đ", 50))},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := storetest.NewInMemoryListingRepository()
			txw := storetest.NewInMemoryTxWriter(repo)
			h := rpc.NewListingHandler(listing.NewListingServiceWithOutbox(repo, txw), nil, nil)
			check := func(op string, got *listingv1.Listing) {
				t.Helper()
				v := got.GetVariants()[0]
				if v.GetName() != tc.want || !proto.Equal(&listingv1.Variant{Options: v.GetOptions()}, &listingv1.Variant{Options: tc.stored}) {
					t.Errorf("%s: variant = %v, want name %q and options %v", op, v, tc.want, tc.stored)
				}
			}
			created, err := h.CreateListing(ownerCtx(), createReq(optionListing(tc.category, tc.sent...)))
			if err != nil {
				t.Fatal(err)
			}
			check("create", created.GetListing())

			again := optionListing(tc.category, tc.sent...)
			again.Id, again.Variants[0].Id = created.GetListing().GetId(), created.GetListing().GetVariants()[0].GetId()
			updated, err := h.UpdateListing(ownerCtx(), &listingv1.UpdateListingRequest{Listing: again})
			if err != nil {
				t.Fatal(err)
			}
			check("update", updated.GetListing())
			for _, row := range txw.Rows() {
				_, msg := decodeProduced(t, row)
				check("event", msg.(*listingv1.ListingChanged).GetListing())
			}
		})
	}
}

func TestVariantOptionsRefused(t *testing.T) {
	red, large := listedOption(colorGroup, "do"), listedOption(sizeGroup, "l")
	for name, l := range map[string]*listingv1.Listing{
		"no option":                 optionListing("cat-fashion"),
		"unknown value":             optionListing("cat-fashion", listedOption(colorGroup, "mau-la")),
		"value of another category": optionListing("cat-electronics", red, large),
		"value without a category":  optionListing("", red),
		"value of another group":    optionListing("cat-fashion", listedOption(sizeGroup, "do")),
		"unspecified group":         optionListing("cat-fashion", listedOption(listingv1.VariantOptionGroup_VARIANT_OPTION_GROUP_UNSPECIFIED, "do")),
		"group of a newer contract": optionListing("cat-fashion", customOption(99, "Đỏ")),
		"repeated group":            optionListing("cat-fashion", red, listedOption(colorGroup, "den")),
		"no choice":                 optionListing("cat-fashion", &listingv1.VariantOption{Group: colorGroup}),
		"empty value":               optionListing("cat-fashion", listedOption(colorGroup, "")),
		"blank text":                optionListing("cat-fashion", customOption(colorGroup, "  ")),
		"51 characters":             optionListing("cat-fashion", customOption(colorGroup, strings.Repeat("đ", 51))),
		"control character":         optionListing("cat-fashion", customOption(colorGroup, "Đỏ\nđậm")),
	} {
		t.Run(name, func(t *testing.T) {
			h, repo := createHandler(t)
			if _, err := h.CreateListing(ownerCtx(), createReq(l)); status.Code(err) != codes.InvalidArgument {
				t.Errorf("create: %v, want InvalidArgument", err)
			}
			if n := countBySeller(t, repo); n != 0 {
				t.Errorf("rows written = %d, want 0", n)
			}
			for caller, ctx := range map[string]context.Context{"owner": ownerCtx(), "admin": adminCtx()} {
				h, repo := variantHandler(5)
				edit := proto.Clone(l).(*listingv1.Listing)
				edit.Id, edit.Title, edit.Variants[0].Id = "L-1", "changed", "V1"
				if _, err := h.UpdateListing(ctx, &listingv1.UpdateListingRequest{Listing: edit}); status.Code(err) != codes.InvalidArgument {
					t.Errorf("update by %s: %v, want InvalidArgument", caller, err)
				}
				if got, _ := repo.Get(t.Context(), "L-1"); got.Title != "Phone" {
					t.Errorf("update by %s was stored: %+v", caller, got)
				}
			}
		})
	}
}

func TestVariantOptionsNeedTheWriteScope(t *testing.T) {
	h, _ := createHandler(t)
	l := optionListing("cat-fashion", listedOption(colorGroup, "mau-la"))
	if _, err := h.CreateListing(typedCtx("seller-a", "user", "listing.read"), createReq(l)); status.Code(err) != codes.PermissionDenied {
		t.Errorf("err = %v, want PermissionDenied", err)
	}
}
