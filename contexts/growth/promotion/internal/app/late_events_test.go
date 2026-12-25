package app_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/config"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestAppSkipsTheLateRegistrationOfAnErasedUserAndGoesOn(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	pool := openPool(t, url)
	s := promoSettings(testkit.FreePort(t), url, brokers)
	s.NewUser = config.NewUser{WelcomeAmount: 20000, InvitedAmount: 30000, VoucherTTL: time.Hour, VerdictTimeout: time.Hour, SweepInterval: time.Minute}
	s.Erasure.TombstoneSecret = "app-test-secret"
	waitServing(t, start(t, s))
	rows := func(query string, args ...any) int {
		var n int
		if err := pool.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		return n
	}
	register := func(user string) {
		testkit.Produce(t, brokers, identityTopic, "one-partition", eventEnvelope(t, "ur-"+user, "platform.identity.v1.UserRegistered",
			&identityv1.UserRegistered{UserId: user, RegisteredAt: timestamppb.Now()}))
	}

	m := hmac.New(sha256.New, []byte("app-test-secret"))
	m.Write([]byte("gone"))
	remembered := hex.EncodeToString(m.Sum(nil))
	testkit.Eventually(t, 90*time.Second, func() bool {
		testkit.Produce(t, brokers, identityTopic, "one-partition", erasedEnvelope(t, "er-gone", "gone"))
		return rows(`SELECT count(*) FROM promotion_erased_users WHERE user_hmac = $1`, remembered) == 1
	})
	register("gone")
	register("here")
	testkit.Eventually(t, 90*time.Second, func() bool {
		return rows(`SELECT count(*) FROM vouchers WHERE owner_user_id = 'here'`) == 1
	})
	if n := rows(`SELECT (SELECT count(*) FROM vouchers WHERE owner_user_id = 'gone') + (SELECT count(*) FROM new_user_voucher_state WHERE user_id = 'gone')`); n != 0 {
		t.Errorf("the late registration of the erased user left %d rows, want 0", n)
	}
}
