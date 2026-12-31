package events_test

import (
	"encoding/json"
	"os"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheGoldenEventOfChatNotifiesItsRecipient(t *testing.T) {
	raw, err := os.ReadFile("../../../chat/internal/events/testdata/chat_message_event.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct{ Envelope, Payload json.RawMessage }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	envelope, message := &eventsv1.EventEnvelope{}, &chatv1.ChatMessage{}
	if err := protojson.Unmarshal(golden.Envelope, envelope); err != nil {
		t.Fatal(err)
	}
	if err := protojson.Unmarshal(golden.Payload, message); err != nil {
		t.Fatal(err)
	}
	if envelope.Payload, err = proto.Marshal(message); err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}

	tx, names := &scriptedTx{}, &fakeNames{name: "Shop One"}
	mustDeliver(t, events.NewChatHandler(&scriptedPool{tx: tx}, names, nil), value)

	want := &notificationv1.Notification{
		UserId:  "buyer-1",
		Code:    chatCode,
		Params:  &notificationv1.NotificationParams{SenderName: proto.String("Shop One"), MessageExcerpt: proto.String("Dạ còn hàng bạn nhé")},
		Type:    notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT,
		LinkUrl: "/chat/t1",
	}
	if len(tx.created) != 1 || !proto.Equal(tx.created[0], want) {
		t.Fatalf("notifications = %v, want one %v", tx.created, want)
	}
	if len(names.calls) != 1 || names.calls[0] != [2]string{"seller-1", "seller-1"} {
		t.Fatalf("resolved names = %v, want the sender and the seller of the event", names.calls)
	}
}

func TestTheGoldenReturnUndoOfOrderNotifiesTheBuyer(t *testing.T) {
	value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/undo_decided_return_provider.golden.json",
		&eventsv1.EventEnvelope{}, &orderv1.UndoDecided{})
	pool := newDB(t)

	mustDeliver(t, events.NewOrderHandler(pool, nil), value)

	if n := one(t, pool, "buyer-1"); n.GetLinkUrl() != "/account/orders/order-3" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
}
