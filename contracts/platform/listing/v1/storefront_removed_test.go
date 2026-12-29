package listingv1_test

import (
	"os"
	"slices"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"gopkg.in/yaml.v3"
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

func TestTheBreakingExceptionsAreClosed(t *testing.T) {
	raw, err := os.ReadFile("../../../buf.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Breaking struct {
			IgnoreOnly map[string][]string `yaml:"ignore_only"`
		} `yaml:"breaking"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	ignored := cfg.Breaking.IgnoreOnly
	if len(ignored) == 0 {
		t.Fatal("no exception was read, the shape of buf.yaml changed")
	}
	for rule, paths := range ignored {
		if slices.Contains(paths, "platform/shop/v1/shop.proto") {
			t.Errorf("%s still excepts shop.proto", rule)
		}
	}
	if slices.Contains(ignored["RPC_NO_DELETE"], "platform/listing/v1/listing.proto") {
		t.Error("RPC_NO_DELETE still excepts listing.proto")
	}
}
