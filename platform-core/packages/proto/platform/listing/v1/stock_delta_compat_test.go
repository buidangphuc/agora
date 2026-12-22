package listingv1_test

import (
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
)

func TestUpdateListingRequestStockDeltaFields(t *testing.T) {
	fd, _ := tcFile(t, listingProto)
	tcShape(t, fd, "UpdateListingRequest", map[string]string{
		"listing":              "1 message:platform.listing.v1.Listing",
		"stock_delta":          "2 int32",
		"variant_stock_deltas": "3 repeated message:platform.listing.v1.VariantStockDelta",
	})
	tcShape(t, fd, "VariantStockDelta", map[string]string{
		"variant_id": "1 string",
		"delta":      "2 int32",
	})
	f := tcFld(t, tcMsg(t, fd, "UpdateListingRequest"), "variant_stock_deltas")
	if !f.IsList() || string(f.Message().Name()) != "VariantStockDelta" {
		t.Errorf("variant_stock_deltas must be repeated VariantStockDelta")
	}
	tcCheck(t, "UpdateListing", tcRPCComment(t, fd, "ListingService", "UpdateListing"), "stock_delta", "variant_stock_deltas", "FAILED_PRECONDITION")
	tcCheck(t, "stock_delta", tcFieldComment(t, fd, "UpdateListingRequest", "stock_delta"), "FAILED_PRECONDITION", "2147483647")
	tcCheck(t, "Listing.stock", tcFieldComment(t, fd, "Listing", "stock"), "stock_delta")
	tcCheck(t, "Variant.stock", tcFieldComment(t, fd, "Variant", "stock"), "VariantStockDelta")
	tcCheck(t, "GetImageUploadUrl", tcRPCComment(t, fd, "ListingService", "GetImageUploadUrl"), "image/webp", "signed header")
}

func TestVariantStockDeltaWireCompatible(t *testing.T) {
	fd, files := tcFile(t, listingProto)
	old := tcOld(t, files, fd, func(p *descriptorpb.FileDescriptorProto) {
		tcDropFields(p, "UpdateListingRequest", func(n int32) bool { return n == 1 })
	})
	newMD, oldMD := tcMsg(t, fd, "UpdateListingRequest"), tcMsg(t, old, "UpdateListingRequest")
	lst := tcNew(t, tcMsg(t, fd, "Listing"), "id", "l-1", "title", "Shoes")
	m := tcNew(t, newMD, "listing", lst, "stock_delta", -3)
	got := tcParseWith(t, m, oldMD)
	if got.Get(tcFld(t, oldMD, "listing")).Message().Get(tcFld(t, tcMsg(t, old, "Listing"), "id")).String() != "l-1" {
		t.Errorf("old reader lost listing: %v", got)
	}
	if len(got.GetUnknown()) == 0 {
		t.Errorf("old reader must keep stock_delta as unknown field")
	}
}
