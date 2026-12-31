package events_test

import (
	"context"
	"log/slog"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
)

type recording struct {
	created []parcel.Parcel
	erased  []string
}

func (r *recording) Create(_ context.Context, _ string, p parcel.Parcel) (bool, error) {
	r.created = append(r.created, p)
	return true, nil
}

func (r *recording) Erase(_ context.Context, _, userID string) error {
	r.erased = append(r.erased, userID)
	return nil
}

func record(t *testing.T, eventType string, payload proto.Message) consume.Record {
	t.Helper()
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e-1", Type: eventType, Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Value: value}
}

func shipped() *orderv1.OrderShipped {
	return &orderv1.OrderShipped{
		OrderId: "o-1", BuyerId: "b-1", SellerId: "s-1", ShopId: "sh-1", TrackingCode: "CC0000000001",
		FromProvince: identityv1.Province_PROVINCE_HA_NOI, ToProvince: identityv1.Province_PROVINCE_CAO_BANG,
		AmountToCollect: 5000, GoodsValue: 4000, Currency: "VND", PromisedAt: timestamppb.Now(),
	}
}

const shippedType = "platform.order.v1.OrderShipped"

func TestAShippedOrderMakesAParcel(t *testing.T) {
	r := &recording{}
	c := events.NewOrderConsumer(r, slog.New(slog.DiscardHandler))
	if err := c.Handle(context.Background(), record(t, shippedType, shipped())); err != nil {
		t.Fatal(err)
	}
	if len(r.created) != 1 {
		t.Fatalf("created = %v", r.created)
	}
	p := r.created[0]
	if p.Code != "CC0000000001" || p.Direction != parcel.ToBuyer || p.OrderID != "o-1" || p.ShopID != "sh-1" ||
		p.FromProvince != 1 || p.ToProvince != 4 || p.AmountToCollect != 5000 || p.GoodsValue != 4000 || p.PromisedAt == nil {
		t.Fatalf("parcel = %+v", p)
	}
}

func TestAnEventOfTodayIsSkipped(t *testing.T) {
	r := &recording{}
	c := events.NewOrderConsumer(r, slog.New(slog.DiscardHandler))
	old := &orderv1.OrderShipped{OrderId: "o-1", BuyerId: "b-1", SellerId: "s-1", Carrier: "x", TrackingCode: "typed"}
	for _, rec := range []consume.Record{
		record(t, shippedType, old),
		record(t, "platform.order.v1.OrderPlaced", &orderv1.OrderPlaced{OrderId: "o-1"}),
	} {
		if err := c.Handle(context.Background(), rec); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.created) != 0 {
		t.Fatalf("created = %v", r.created)
	}
}

func TestAnUnreadableShippedEventIsDeadLettered(t *testing.T) {
	c := events.NewOrderConsumer(&recording{}, slog.New(slog.DiscardHandler))
	noCode := shipped()
	noCode.TrackingCode = ""
	for _, rec := range []consume.Record{{Value: []byte("\xff\xff")}, record(t, shippedType, noCode)} {
		if err := c.Handle(context.Background(), rec); err == nil {
			t.Error("accepted")
		}
	}
}

func TestAHalfFilledShippedEventIsDeadLettered(t *testing.T) {
	for name, drop := range map[string]func(*orderv1.OrderShipped){
		"shop":          func(e *orderv1.OrderShipped) { e.ShopId = "" },
		"from province": func(e *orderv1.OrderShipped) { e.FromProvince = 0 },
		"to province":   func(e *orderv1.OrderShipped) { e.ToProvince = 0 },
		"currency":      func(e *orderv1.OrderShipped) { e.Currency = "" },
	} {
		r := &recording{}
		c := events.NewOrderConsumer(r, slog.New(slog.DiscardHandler))
		ev := shipped()
		drop(ev)
		if err := c.Handle(context.Background(), record(t, shippedType, ev)); err == nil {
			t.Errorf("without %s: %v", name, err)
		}
		if len(r.created) != 0 {
			t.Errorf("without %s: created = %v", name, r.created)
		}
	}
}

func TestAnErasedUserReachesTheStore(t *testing.T) {
	r := &recording{}
	c := events.NewErasureConsumer(r)
	if err := c.Handle(context.Background(), record(t, "platform.identity.v1.UserErased", &identityv1.UserErased{UserId: "u-1"})); err != nil {
		t.Fatal(err)
	}
	if len(r.erased) != 1 || r.erased[0] != "u-1" {
		t.Fatalf("erased = %v", r.erased)
	}
	if err := c.Handle(context.Background(), record(t, "platform.identity.v1.UserErased", &identityv1.UserErased{})); err == nil {
		t.Fatal("an event without a user id was accepted")
	}
}

func TestParcelMovedCarriesTheParcel(t *testing.T) {
	p := parcel.Parcel{Code: "CC1", Direction: parcel.ToBuyer, OrderID: "o-1", State: parcel.DeliveryFailed, Version: 5, Attempts: 1}
	row, err := events.Moved(p, parcel.Refused)
	if err != nil {
		t.Fatal(err)
	}
	var env eventsv1.EventEnvelope
	var moved logisticsv1.ParcelMoved
	if err := proto.Unmarshal(row.Payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &moved); err != nil {
		t.Fatal(err)
	}
	if row.AggregateID != "o-1" || env.GetType() != "platform.logistics.v1.ParcelMoved" || moved.GetVersion() != 5 ||
		moved.GetState() != logisticsv1.ParcelState_PARCEL_STATE_DELIVERY_FAILED || moved.GetReason() != logisticsv1.ParcelReason_PARCEL_REASON_REFUSED {
		t.Fatalf("row = %+v, event = %v", row, &moved)
	}
	again, err := events.Moved(p, parcel.Refused)
	if err != nil || again.EventID != row.EventID {
		t.Fatalf("event id of one version changed: %s %s", row.EventID, again.EventID)
	}
}
