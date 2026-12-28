package app_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	shopTopic    = "shop.events"
	shopDLQTopic = "shop.events.listing.dlq"
)

func shopEnvelope(t *testing.T, typ string, msg proto.Message) []byte {
	t.Helper()
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "evt-" + typ, Type: "platform.shop.v1." + typ, OccurredAt: timestamppb.Now(), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestShopEventsAreReadFromTheStart(t *testing.T) {
	url := migratedURL(t)
	pool := openPool(t, url)
	brokers := testkit.Redpanda(t)
	testkit.Produce(t, brokers, shopTopic, "shop-1", shopEnvelope(t, "ShopChanged", &shopv1.ShopChanged{
		ShopId: "shop-1", OwnerId: "owner-1", Status: shopv1.ShopStatus_SHOP_STATUS_CLOSED,
		Province: identityv1.Province_PROVINCE_HA_NOI, Version: 2, ChangedAt: timestamppb.Now(),
	}))
	testkit.Produce(t, brokers, shopTopic, "poison", []byte{0xff, 0xff, 0xff, 0xff})

	r := start(t, domainSettings(testkit.FreePort(t), url, brokers))
	waitServing(t, r)

	testkit.Eventually(t, 60*time.Second, func() bool {
		var status, province string
		err := pool.QueryRow(t.Context(), `SELECT status, province FROM shops_copy WHERE shop_id = 'shop-1' AND owner_id = 'owner-1' AND version = 2`).
			Scan(&status, &province)
		return err == nil && status == "closed" && province == "ha_noi"
	})
	if recs := testkit.ReadAll(t, brokers, shopDLQTopic, 1, 60*time.Second); len(recs) != 1 {
		t.Fatalf("DLQ records = %d, want 1", len(recs))
	}

	testkit.Produce(t, brokers, shopTopic, "shop-1", shopEnvelope(t, "ShopErased", &shopv1.ShopErased{
		ShopId: "shop-1", OwnerId: "owner-1", ErasedAt: timestamppb.Now(),
	}))
	testkit.Eventually(t, 60*time.Second, func() bool {
		var n int
		err := pool.QueryRow(t.Context(), `SELECT count(*) FROM shops_copy`).Scan(&n)
		return err == nil && n == 0
	})
}
