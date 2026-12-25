package settlement_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

func TestASettlementOutsideMovesNoMoney(t *testing.T) {
	payload, err := proto.Marshal(&orderv1.ReturnSettledOutside{ReturnId: "r1", OrderId: "o1", BuyerId: "b1", SellerId: "s1", RefundAmount: 1000})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e1", Type: "platform.order.v1.ReturnSettledOutside", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	a := &scriptedApplier{}
	if err := settlement.NewHandler(a, quiet).Handle(t.Context(), consume.Record{Key: []byte("o1"), Value: value}); err != nil {
		t.Fatal(err)
	}
	wantCalls(t, a)
}
