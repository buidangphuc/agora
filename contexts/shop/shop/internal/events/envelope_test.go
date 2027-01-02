package events_test

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

func TestEveryChangeIsAnnouncedOnce(t *testing.T) {
	ctx := context.Background()
	pool, err := postgres.Open(ctx, config.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := store.NewPostgres(pool)

	id := uuid.NewString()
	v, _, err := s.Create(ctx, shop.Shop{
		ID: id, OwnerID: "seller-1", Name: "Nhà Sách An Nhiên", Slug: shop.DefaultSlug(id),
		Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", Theme: shop.ThemeDefault,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*shop.Shop){
		func(x *shop.Shop) { x.Tagline = "Sách hay" },
		func(x *shop.Shop) { x.ClosedByOwner = true },
		func(x *shop.Shop) { x.ClosedByOwner = true },
		func(x *shop.Shop) {
			x.Suspended, x.SuspendCode, x.SuspendReason = true, shop.SuspendOther, "hàng giả"
		},
	} {
		if _, err := s.Change(ctx, v.ID, func(x *shop.Shop) error { change(x); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Erase(ctx, "event-1", "seller-1"); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `SELECT event_id, aggregate_id, event_type, payload FROM outbox_events ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var versions []int64
	var statuses []shopv1.ShopStatus
	erased := 0
	seen := map[string]bool{}
	for rows.Next() {
		var eventID, aggregate, eventType string
		var payload []byte
		if err := rows.Scan(&eventID, &aggregate, &eventType, &payload); err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(payload, &env); err != nil {
			t.Fatal(err)
		}
		if aggregate != v.ID || env.GetEventId() != eventID || env.GetType() != eventType || seen[eventID] {
			t.Errorf("row %s key %s type %s envelope %s/%s", eventID, aggregate, eventType, env.GetEventId(), env.GetType())
		}
		seen[eventID] = true
		for _, secret := range []string{"Nhà Sách", "00004", "hàng giả"} {
			if bytes.Contains(env.GetPayload(), []byte(secret)) {
				t.Errorf("%s holds %q", eventType, secret)
			}
		}
		switch eventType {
		case "platform.shop.v1.ShopChanged":
			var m shopv1.ShopChanged
			if err := proto.Unmarshal(env.GetPayload(), &m); err != nil {
				t.Fatal(err)
			}
			if m.GetShopId() != v.ID || m.GetOwnerId() != "seller-1" || m.GetProvince() != identityv1.Province_PROVINCE_HA_NOI || !m.GetChangedAt().IsValid() {
				t.Errorf("ShopChanged = %v", &m)
			}
			versions = append(versions, m.GetVersion())
			statuses = append(statuses, m.GetStatus())
		case "platform.shop.v1.ShopErased":
			var m shopv1.ShopErased
			if err := proto.Unmarshal(env.GetPayload(), &m); err != nil {
				t.Fatal(err)
			}
			if m.GetShopId() != v.ID || m.GetOwnerId() != "seller-1" || !m.GetErasedAt().IsValid() {
				t.Errorf("ShopErased = %v", &m)
			}
			erased++
		default:
			t.Errorf("unknown event %s", eventType)
		}
	}
	if !slices.Equal(versions, []int64{1, 2, 3, 4}) || erased != 1 {
		t.Errorf("versions = %v, erased = %d, want 1..4 and 1", versions, erased)
	}
	want := []shopv1.ShopStatus{
		shopv1.ShopStatus_SHOP_STATUS_ACTIVE, shopv1.ShopStatus_SHOP_STATUS_ACTIVE,
		shopv1.ShopStatus_SHOP_STATUS_CLOSED, shopv1.ShopStatus_SHOP_STATUS_SUSPENDED,
	}
	if !slices.Equal(statuses, want) {
		t.Errorf("statuses = %v", statuses)
	}
}

func TestShopEventsHoldNoPersonalData(t *testing.T) {
	for _, c := range []struct {
		message proto.Message
		allowed []string
	}{
		{&shopv1.ShopChanged{}, []string{"shop_id", "owner_id", "status", "province", "version", "changed_at"}},
		{&shopv1.ShopErased{}, []string{"shop_id", "owner_id", "erased_at"}},
	} {
		d := c.message.ProtoReflect().Descriptor()
		var got []string
		for i := range d.Fields().Len() {
			got = append(got, string(d.Fields().Get(i).Name()))
		}
		if !slices.Equal(got, c.allowed) {
			t.Errorf("%s has %v, allowed %v", protoreflect.Name(d.Name()), got, c.allowed)
		}
	}
}
