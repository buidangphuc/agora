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
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func eventEnvelope(t *testing.T, eventID, typ string, payload proto.Message) []byte {
	t.Helper()
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: typ, Payload: body})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAppGivesEachNewUserOneVoucherFromIdentityAndReferralEvents(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	pool := openPool(t, url)
	s := promoSettings(testkit.FreePort(t), url, brokers)
	s.NewUser = config.NewUser{
		WelcomeAmount: 20000, InvitedAmount: 30000, MinSpend: 100000,
		VoucherTTL: time.Hour, VerdictTimeout: time.Hour, SweepInterval: time.Hour,
	}
	waitServing(t, start(t, s))

	register := func(user, code string) {
		testkit.Produce(t, brokers, identityTopic, "users", eventEnvelope(t, "ur-"+user, "platform.identity.v1.UserRegistered",
			&identityv1.UserRegistered{UserId: user, ReferralCode: code, RegisteredAt: timestamppb.Now()}))
	}
	attribute := func(user string) {
		testkit.Produce(t, brokers, "referral.events", "users", eventEnvelope(t, "ra-"+user, "platform.referral.v1.ReferralAttributed",
			&referralv1.ReferralAttributed{RefereeId: user, ReferrerId: "inviter", AttributedAt: timestamppb.Now()}))
	}
	vouchers := func(user string) (n int, total int64) {
		if err := pool.QueryRow(t.Context(), `SELECT count(*), coalesce(sum(discount_value), 0) FROM vouchers WHERE owner_user_id = $1 AND active`, user).
			Scan(&n, &total); err != nil {
			t.Fatal(err)
		}
		return n, total
	}
	waitForVoucher := func(user string, amount int64) {
		t.Helper()
		testkit.Eventually(t, 60*time.Second, func() bool { n, _ := vouchers(user); return n > 0 })
		if n, total := vouchers(user); n != 1 || total != amount {
			t.Fatalf("%s owns %d vouchers worth %d, want one of %d", user, n, total, amount)
		}
	}

	register("u1", "")
	register("u2", "REFAAAA1111")
	attribute("u2")
	waitForVoucher("u1", 20000)
	waitForVoucher("u2", 30000)

	register("u1", "")
	register("u2", "REFAAAA1111")
	attribute("u2")
	register("u3", "REFAAAA1111")
	attribute("u3")
	waitForVoucher("u3", 30000)
	waitForVoucher("u1", 20000)
	waitForVoucher("u2", 30000)

	testkit.Produce(t, brokers, identityTopic, "users", erasedEnvelope(t, "ue-u3", "u3"))
	testkit.Eventually(t, 60*time.Second, func() bool { n, _ := vouchers("u3"); return n == 0 })
}
