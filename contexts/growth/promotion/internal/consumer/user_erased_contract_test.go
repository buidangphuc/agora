package consumer_test

import (
	"log/slog"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/voucher"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestTheErasureThatIdentityProducesEndsTheWelcomeVoucher(t *testing.T) {
	e := newEnv(t)
	seedOwnedVoucher(t, e, "v-1", "NU-1", "user-1")
	seedOwnedVoucher(t, e, "v-2", "NU-2", "user-2")
	logger := slog.New(slog.DiscardHandler)
	vouchers := voucher.New(store.NewPostgresVoucherRepository(e.pool), store.NewPostgresReservationRepository(e.pool), auditx.NewGate(nil, logger), logger)
	listed := func(user string) int {
		t.Helper()
		got, err := vouchers.ListMyVouchers(t.Context(), user)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}
	if listed("user-1") != 1 {
		t.Fatal("the welcome voucher is not listed before the erasure")
	}
	value := testkit.GoldenEvent(t, "../../../../identity/identity/internal/identity/testdata/user_erased.golden.json",
		&eventsv1.EventEnvelope{}, &identityv1.UserErased{})
	if err := consumer.NewErasureHandler(e.pool, e.cfg)(t.Context(), consume.Record{Topic: identityTopic, Value: value}); err != nil {
		t.Fatal(err)
	}
	if voucherActive(t, e, "v-1") || listed("user-1") != 0 {
		t.Fatal("the voucher of the erased user is still active")
	}
	if !voucherActive(t, e, "v-2") || listed("user-2") != 1 {
		t.Fatal("the voucher of another user changed")
	}
	got, err := vouchers.ValidateAndReserve(t.Context(), "res-1", "NU-1", "user-1", 600000, "")
	if err != nil || got.Valid || got.Refusal != promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE {
		t.Fatalf("reservation = %+v, %v, want INACTIVE", got, err)
	}
}
