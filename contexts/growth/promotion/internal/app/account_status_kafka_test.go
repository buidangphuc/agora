package app_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestABanBeforeTheFirstStartIsApplied(t *testing.T) {
	// Scenario: Account status: A ban sent before the first start is applied
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	testkit.Produce(t, brokers, identityTopic, "seller-1", eventEnvelope(t, "st-1", "platform.identity.v1.UserStatusChanged",
		&identityv1.UserStatusChanged{UserId: "seller-1", Status: identityv1.UserStatus_USER_STATUS_BANNED, ChangedAt: timestamppb.Now()}))
	pool := openPool(t, url)

	waitServing(t, start(t, promoSettings(testkit.FreePort(t), url, brokers)))

	testkit.Eventually(t, 90*time.Second, func() bool {
		var n int
		err := pool.QueryRow(t.Context(), `SELECT count(*) FROM promotion_account_status WHERE user_id = 'seller-1' AND status = 'banned'`).Scan(&n)
		return err == nil && n == 1
	})
}
