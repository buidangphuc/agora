package rpc_test

import (
	"math"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestUpdateListingVariantStockMaximum(t *testing.T) {
	h, repo := variantHandler(math.MaxInt32 - 1)
	restock := func(delta int32) error {
		req := variantUpdate(&listingv1.Variant{Id: "V1", Options: named("Red"), Price: 100})
		req.VariantStockDeltas = []*listingv1.VariantStockDelta{{VariantId: "V1", Delta: delta}}
		_, err := h.UpdateListing(ownerCtx(), req)
		return err
	}
	if err := restock(2); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("one above the maximum: code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
	if got, _ := repo.Get(t.Context(), "L-1"); got.Variants[0].Stock != math.MaxInt32-1 {
		t.Fatalf("stock after the refusal = %d, want it unchanged", got.Variants[0].Stock)
	}
	if err := restock(1); err != nil {
		t.Fatalf("maximum: %v", err)
	}
	if got, _ := repo.Get(t.Context(), "L-1"); got.Variants[0].Stock != math.MaxInt32 {
		t.Fatalf("stock = %d, want the maximum", got.Variants[0].Stock)
	}
}
