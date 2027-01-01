package store_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
)

func listOne(t *testing.T, repo *store.Notifications, user string) *notificationv1.Notification {
	t.Helper()
	got, _, err := repo.ListNotifications(context.Background(), user, 0, 10, 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("list = %v err = %v, want one", got, err)
	}
	return got[0]
}

func TestANoticeKeepsItsCodeAndEveryParameter(t *testing.T) {
	repo := store.NewNotifications(notifDB(t))
	params := &notificationv1.NotificationParams{
		OrderId: proto.String("O1"), ListingId: proto.String("L1"), ListingTitle: proto.String(`Giày "$&" {reason}`),
		SenderName: proto.String("an"), TrackingCode: proto.String("T1"),
		Amount: proto.Int64(1<<53 + 1), PreviousAmount: proto.Int64(1 << 62), Xu: proto.Int64(10000),
		Currency: proto.String("VND"), Stock: proto.Int32(0),
		Deadline:         timestamppb.New(time.Date(2026, 12, 31, 1, 2, 3, 4000, time.UTC)),
		ModerationReason: listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT.Enum(),
		MessageExcerpt:   proto.String(""), SenderErased: proto.Bool(false),
		ParcelReason:       logisticsv1.ParcelReason_PARCEL_REASON_NO_ANSWER.Enum(),
		CancelReason:       orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST.Enum(),
		UndoKind:           orderv1.UndoKind_UNDO_KIND_GOODWILL.Enum(),
		ReturnReason:       orderv1.ReturnReason_RETURN_REASON_DAMAGED.Enum(),
		RejectReason:       orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED.Enum(),
		PaymentMethod:      paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO.Enum(),
		PayoutFailure:      paymentv1.PayoutFailure_PAYOUT_FAILURE_ACCOUNT_CLOSED.Enum(),
		PayoutRejectReason: paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_ON_REQUEST.Enum(),
		DebtCause:          paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_REFUND.Enum(),
		AdjustmentReason:   paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID.Enum(),
		UnmatchedReason:    paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_WRONG_AMOUNT.Enum(),
		Units:              proto.Int32(3),
		OrderMoneyHeld:     proto.Bool(true),
		CashState:          orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED.Enum(),
	}
	set := 0
	params.ProtoReflect().Range(func(protoreflect.FieldDescriptor, protoreflect.Value) bool {
		set++
		return true
	})
	if fields := params.ProtoReflect().Descriptor().Fields(); fields.Len() != set {
		t.Fatalf("NotificationParams has %d fields, this test sets %d", fields.Len(), set)
	}
	code := notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_REJECTED_SELLER
	if _, err := repo.CreateNotification(context.Background(), &notificationv1.Notification{UserId: "alice", Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER, Code: code, Params: params}); err != nil {
		t.Fatal(err)
	}

	got := listOne(t, repo, "alice")

	if got.GetCode() != code || !proto.Equal(got.GetParams(), params) {
		t.Fatalf("code = %v params = %v, want %v %v", got.GetCode(), got.GetParams(), code, params)
	}
}

func TestAnOrderNoticeReadsBackWithoutParameters(t *testing.T) {
	repo := store.NewNotifications(notifDB(t))
	if _, err := repo.CreateNotification(context.Background(), note("n1", "alice", "order")); err != nil {
		t.Fatal(err)
	}

	got := listOne(t, repo, "alice")

	if got.GetCode() != 0 || got.Params != nil || got.GetLinkUrl() != "/order" {
		t.Fatalf("notice = %v, want it without code and params", got)
	}
}

func TestStoredParametersOfANewerVersionAreRead(t *testing.T) {
	pool := notifDB(t)
	insert := func(id, user, params string) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), `INSERT INTO notifications (id, user_id, type, code, params, audience) VALUES ($1, $2, 1, 15, $3, 1)`, id, user, params); err != nil {
			t.Fatal(err)
		}
	}
	insert("n1", "alice", `{"listingId":"L1","fromALaterVersion":1}`)
	insert("n2", "bob", `[1]`)
	repo := store.NewNotifications(pool)

	if got := listOne(t, repo, "alice").GetParams().GetListingId(); got != "L1" {
		t.Fatalf("listing id = %q, want L1", got)
	}
	if got, _, err := repo.ListNotifications(context.Background(), "bob", 0, 10, 0); err == nil {
		t.Fatalf("an unreadable value was read as %v", got)
	}
}
