package events_test

import (
	"context"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/parcel"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestOrderShippedOfOrderMakesAParcel(t *testing.T) {
	promised := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	base := parcel.Parcel{
		Direction: parcel.ToBuyer, BuyerID: "buyer-1", SellerID: "seller-1", ShopID: "shop-1",
		FromProvince: 1, ToProvince: 4, GoodsValue: 280000, Currency: "VND", PromisedAt: &promised,
	}
	cod := base
	cod.Code, cod.OrderID, cod.AmountToCollect = "CC1234567897", "order-1", 300000
	paid := base
	paid.Code, paid.OrderID = "CC0000000422", "order-2"

	for name, want := range map[string]parcel.Parcel{"order_shipped_cod": cod, "order_shipped_paid": paid} {
		t.Run(name, func(t *testing.T) {
			value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/"+name+".golden.json",
				&eventsv1.EventEnvelope{}, &orderv1.OrderShipped{})
			r := &recording{}
			if err := events.NewOrderConsumer(r, slog.New(slog.DiscardHandler)).Handle(context.Background(), consume.Record{Value: value}); err != nil {
				t.Fatal(err)
			}
			if len(r.created) != 1 || !reflect.DeepEqual(r.created[0], want) {
				t.Fatalf("created = %+v, want %+v", r.created, want)
			}
		})
	}
}
