package app_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func TestShopEventsAreReadFromTheStart(t *testing.T) {
	// Scenario: Ads and shop: From the start of the topic
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	testkit.Produce(t, brokers, "shop.events", "shop-bad", []byte("not an envelope"))
	testkit.Produce(t, brokers, "shop.events", "shop-1", eventEnvelope(t, "sh-1", "platform.shop.v1.ShopChanged",
		&shopv1.ShopChanged{ShopId: "shop-1", OwnerId: "seller-1", Status: shopv1.ShopStatus_SHOP_STATUS_CLOSED, Version: 2}))
	pool := openPool(t, url)

	waitServing(t, start(t, promoSettings(testkit.FreePort(t), url, brokers)))

	testkit.Eventually(t, 90*time.Second, func() bool {
		var n int
		err := pool.QueryRow(t.Context(), `SELECT count(*) FROM promotion_shop_status WHERE shop_id = 'shop-1' AND status = 'closed'`).Scan(&n)
		return err == nil && n == 1
	})
	testkit.ReadAll(t, brokers, "shop.events.promotion.dlq", 1, 90*time.Second)
}
