package app_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestAppSkipsTheLateRegistrationOfAnErasedUserAndGoesOn(t *testing.T) {
	url := migratedSchema(t)
	brokers := testkit.Redpanda(t)
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := withBrokers(settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}), brokers)
	s.Erasure.TombstoneSecret = "app-test-secret"
	waitServing(t, startApp(t, s))

	m := hmac.New(sha256.New, []byte("app-test-secret"))
	m.Write([]byte("gone"))
	remembered := hex.EncodeToString(m.Sum(nil))
	testkit.Eventually(t, 90*time.Second, func() bool {
		testkit.Produce(t, brokers, "identity.events", "one-partition", envelopeBytes(t, "er-gone", "platform.identity.v1.UserErased",
			&identityv1.UserErased{UserId: "gone", ErasedAt: timestamppb.Now()}))
		return hasRow(t, pool, `SELECT count(*) FROM referral_erased_users WHERE user_hmac = $1`, remembered)
	})
	for _, user := range []string{"gone", "here"} {
		testkit.Produce(t, brokers, "identity.events", "one-partition", envelopeBytes(t, "ur-"+user, "platform.identity.v1.UserRegistered",
			&identityv1.UserRegistered{UserId: user, RegisteredAt: timestamppb.Now()}))
	}
	testkit.Eventually(t, 90*time.Second, func() bool {
		return hasRow(t, pool, `SELECT count(*) FROM referral_accounts WHERE user_id = 'here'`)
	})
	if hasRow(t, pool, `SELECT count(*) FROM referral_accounts WHERE user_id = 'gone'`) {
		t.Error("the late registration of the erased user was stored")
	}
}
