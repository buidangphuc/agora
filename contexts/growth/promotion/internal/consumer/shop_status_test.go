package consumer_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func shopRecord(t testing.TB, typ string, msg proto.Message) consume.Record {
	return consume.Record{Topic: "shop.events", Key: []byte("shop-1"), Value: envelope(t, "sh-1", typ, msg)}
}

func TestShopEventsAreAppliedToTheStoredStatus(t *testing.T) {
	// Scenario: Ads and shop: Order and erasure
	e := newEnv(t)
	h := consumer.NewShopStatusHandler(e.pool, e.cfg)
	changed := &shopv1.ShopChanged{ShopId: "shop-1", OwnerId: "u1", Status: shopv1.ShopStatus_SHOP_STATUS_SUSPENDED, Version: 2}

	for name, rec := range map[string]consume.Record{
		"no shop id":           shopRecord(t, "platform.shop.v1.ShopChanged", &shopv1.ShopChanged{OwnerId: "u1", Status: changed.Status, Version: 1}),
		"no owner":             shopRecord(t, "platform.shop.v1.ShopChanged", &shopv1.ShopChanged{ShopId: "shop-1", Status: changed.Status, Version: 1}),
		"no status":            shopRecord(t, "platform.shop.v1.ShopChanged", &shopv1.ShopChanged{ShopId: "shop-1", OwnerId: "u1", Version: 1}),
		"no version":           shopRecord(t, "platform.shop.v1.ShopChanged", &shopv1.ShopChanged{ShopId: "shop-1", OwnerId: "u1", Status: changed.Status}),
		"erased without owner": shopRecord(t, "platform.shop.v1.ShopErased", &shopv1.ShopErased{ShopId: "shop-1"}),
	} {
		if err := h(t.Context(), rec); !isPermanent(err) {
			t.Fatalf("%s: err = %v, want permanent", name, err)
		}
	}

	if err := h(t.Context(), shopRecord(t, "platform.shop.v1.ShopChanged", changed)); err != nil {
		t.Fatalf("ShopChanged: %v", err)
	}
	const stored = `SELECT count(*) FROM promotion_shop_status WHERE shop_id = 'shop-1' AND owner_id = 'u1' AND status = 'suspended' AND version = 2`
	if n := count(t, e.pool, stored); n != 1 {
		t.Fatalf("stored rows = %d, want 1", n)
	}
	if err := h(t.Context(), shopRecord(t, "platform.shop.v1.ShopErased", &shopv1.ShopErased{ShopId: "shop-1", OwnerId: "u1"})); err != nil {
		t.Fatalf("ShopErased: %v", err)
	}
	if n := count(t, e.pool, `SELECT count(*) FROM promotion_shop_status`); n != 0 {
		t.Fatalf("rows after ShopErased = %d, want 0", n)
	}
}
