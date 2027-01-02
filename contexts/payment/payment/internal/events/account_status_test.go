package events_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestTheErasureDeletesTheStatus(t *testing.T) {
	r := newRig(t)
	h := events.NewAccountStatusHandler(r.w, quietLogger())
	for _, rec := range []struct {
		user   string
		status identityv1.UserStatus
	}{{"S", identityv1.UserStatus_USER_STATUS_BANNED}, {"T", identityv1.UserStatus_USER_STATUS_BANNED}} {
		if err := h.Handle(context.Background(), envelope(t, "e-"+rec.user, statusChangedType, &identityv1.UserStatusChanged{
			UserId: rec.user, Status: rec.status, ChangedAt: timestamppb.Now(),
		})); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Handle(context.Background(), userErased(t, "e-3", "S")); err != nil {
		t.Fatal(err)
	}
	var left []string
	rows, err := r.pool.Query(context.Background(), `SELECT user_id FROM payment_account_status`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		left = append(left, id)
	}
	if len(left) != 1 || left[0] != "T" {
		t.Fatalf("status rows %v, want only T", left)
	}
}

func TestAccountStatusRejectsMalformedEvents(t *testing.T) {
	r := newRig(t)
	h := events.NewAccountStatusHandler(r.w, quietLogger())
	for name, rec := range map[string]*identityv1.UserStatusChanged{
		"no user":       {Status: identityv1.UserStatus_USER_STATUS_BANNED, ChangedAt: timestamppb.Now()},
		"no changed_at": {UserId: "S", Status: identityv1.UserStatus_USER_STATUS_BANNED},
	} {
		if err := h.Handle(context.Background(), envelope(t, "e", statusChangedType, rec)); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	if err := h.Handle(context.Background(), userErased(t, "e", "")); err == nil {
		t.Fatal("UserErased without a user was accepted")
	}
}

func TestOnlyTheBannedStatusHoldsAPayout(t *testing.T) {
	r := newRig(t)
	h := events.NewAccountStatusHandler(r.w, quietLogger())
	ctx := context.Background()
	payout := func(user, key string) error {
		_, err := r.w.RequestPayoutTx(ctx, store.PayoutRequest{
			SellerID: user, Amount: 1, BankCode: "VCB", AccountNumber: "100001", AccountName: "A", IdempotencyKey: key,
		})
		return err
	}
	send := func(user string, status identityv1.UserStatus, at time.Time) {
		t.Helper()
		if err := h.Handle(ctx, envelope(t, "e-"+user, statusChangedType, &identityv1.UserStatusChanged{
			UserId: user, Status: status, ChangedAt: timestamppb.New(at),
		})); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now()
	for number := range identityv1.UserStatus_name {
		status := identityv1.UserStatus(number)
		user := fmt.Sprintf("u-%d", number)
		if err := storetest.Released(ctx, r.pool, "o-"+user, user, 10); err != nil {
			t.Fatal(err)
		}
		send(user, status, at)
		want := status == identityv1.UserStatus_USER_STATUS_BANNED
		if err := payout(user, "k-"+user); errors.Is(err, store.ErrSellerBanned) != want || (!want && err != nil) {
			t.Errorf("after %s the payout = %v", status, err)
		}
		send(user, identityv1.UserStatus(99), at.Add(time.Hour))
		if err := payout(user, "k2-"+user); errors.Is(err, store.ErrSellerBanned) != want || (!want && err != nil) {
			t.Errorf("after %s and an unknown status the payout = %v", status, err)
		}
	}
}
