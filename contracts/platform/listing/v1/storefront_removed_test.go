package listingv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestTheStorefrontContractIsGone(t *testing.T) {
	fd, _ := tcFile(t, "platform/listing/v1/listing.proto")
	svc := fd.Services().ByName("ListingService")
	for _, rpc := range []protoreflect.Name{"UpsertStorefront", "GetStorefront", "BatchGetStorefronts"} {
		if svc.Methods().ByName(rpc) != nil {
			t.Errorf("rpc %s is still there", rpc)
		}
	}
	for _, msg := range []protoreflect.Name{"Storefront", "ShopSummary", "UpsertStorefrontRequest", "UpsertStorefrontResponse",
		"GetStorefrontRequest", "GetStorefrontResponse", "BatchGetStorefrontsRequest", "BatchGetStorefrontsResponse"} {
		if fd.Messages().ByName(msg) != nil {
			t.Errorf("message %s is still there", msg)
		}
	}
	for _, rpc := range []protoreflect.Name{"SetFeaturedListings", "ListFeaturedListings"} {
		if svc.Methods().ByName(rpc) == nil {
			t.Errorf("rpc %s is gone", rpc)
		}
	}
}

func TestImportShopIsGoneFromTheContract(t *testing.T) {
	fd, _ := tcFile(t, "platform/shop/v1/shop.proto")
	if fd.Services().ByName("ShopService").Methods().ByName("ImportShop") != nil {
		t.Error("rpc ImportShop is still there")
	}
	for _, msg := range []protoreflect.Name{"ImportShopRequest", "ImportShopResponse"} {
		if fd.Messages().ByName(msg) != nil {
			t.Errorf("message %s is still there", msg)
		}
	}
}
