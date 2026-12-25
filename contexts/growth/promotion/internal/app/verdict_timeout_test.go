package app_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/config"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestRunIssuesTheWelcomeVoucherAfterTheVerdictTimeout(t *testing.T) {
	const timeout = 4 * time.Second
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := promoSettings(testkit.FreePort(t), url, brokers)
	s.NewUser = config.NewUser{
		WelcomeAmount: 20000, InvitedAmount: 30000, MinSpend: 100000, VoucherTTL: time.Hour,
		VerdictTimeout: timeout, SweepInterval: time.Second, ReservationTTL: time.Minute,
	}
	r := start(t, s)
	waitServing(t, r)
	conn := dial(t, url)
	mine := func() []*promotionv1.Voucher {
		ctx, cancel := context30(t)
		defer cancel()
		resp, err := promotionv1.NewVoucherServiceClient(r.conn).ListMyVouchers(withPrincipal(ctx, "alice", "user"), &promotionv1.ListMyVouchersRequest{})
		if err != nil {
			t.Fatalf("ListMyVouchers: %v", err)
		}
		return resp.GetVouchers()
	}

	body, err := proto.Marshal(&identityv1.UserRegistered{UserId: "alice", ReferralCode: "INVITE", RegisteredAt: timestamppb.Now()})
	if err != nil {
		t.Fatal(err)
	}
	event, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "ev-alice", Type: "platform.identity.v1.UserRegistered", Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	testkit.Produce(t, brokers, identityTopic, "alice", event)
	var registered time.Time
	testkit.Eventually(t, 60*time.Second, func() bool {
		return conn.QueryRow(t.Context(), `SELECT registered_at FROM new_user_voucher_state WHERE user_id = 'alice' AND registered`).Scan(&registered) == nil
	})
	if got := mine(); len(got) != 0 {
		t.Fatalf("vouchers before the timeout = %v, want none", got)
	}

	var got []*promotionv1.Voucher
	testkit.Eventually(t, 5*timeout, func() bool { got = mine(); return len(got) > 0 })
	if len(got) != 1 || got[0].GetDiscountValue() != 20000 || got[0].GetKind() != promotionv1.VoucherKind_VOUCHER_KIND_NEW_USER {
		t.Fatalf("vouchers after the timeout = %v, want one new-user voucher of 20000", got)
	}
	if waited := got[0].GetStartsAt().AsTime().Sub(registered); waited < timeout {
		t.Errorf("issued %v after the registration, want at least %v", waited, timeout)
	}
}
