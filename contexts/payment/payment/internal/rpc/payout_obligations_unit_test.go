package rpc_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type obligationsCall struct {
	user string
	hold store.Holdback
}

type scriptedObligations struct {
	*fake.InMemoryLedgerRepository
	out   store.PayoutObligations
	err   error
	calls []obligationsCall
}

func (l *scriptedObligations) PayoutObligations(_ context.Context, userID string, hold store.Holdback) (store.PayoutObligations, error) {
	l.calls = append(l.calls, obligationsCall{userID, hold})
	return l.out, l.err
}

var obligationsNow = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

func newObligationsHandler(t *testing.T, ledger store.LedgerRepository) *rpc.Handler {
	t.Helper()
	s := newStores()
	svc, err := payment.NewService(s.payments, s.wallets, &mockOrderClient{}, discardLogger(), s.writer, s.attempts, ledger, s.settlement,
		payment.WithPayoutHold(hold), payment.WithClock(func() time.Time { return obligationsNow }))
	if err != nil {
		t.Fatal(err)
	}
	return newHandler(t, svc, permissiveAudit)
}

func TestPayoutObligationsKeepTheirFieldsAndUseTheHoldPolicy(t *testing.T) {
	ledger := &scriptedObligations{
		InMemoryLedgerRepository: fake.NewInMemoryLedgerRepository(),
		out:                      store.PayoutObligations{Available: 1, Held: 2, Pending: 3, Debt: 4},
	}
	res, err := newObligationsHandler(t, ledger).GetPayoutObligations(serviceCtx(internalScope), &paymentv1.GetPayoutObligationsRequest{UserId: "S"})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetAvailableBalance() != 1 || res.GetHeldBalance() != 2 || res.GetPendingPayouts() != 3 || res.GetDebtBalance() != 4 {
		t.Fatalf("got %v, want available 1, held 2, pending 3, debt 4", res)
	}
	want := []obligationsCall{{"S", store.Holdback{Window: 7 * 24 * time.Hour, Now: obligationsNow}}}
	if !slices.Equal(ledger.calls, want) {
		t.Fatalf("ledger read with %+v, want %+v", ledger.calls, want)
	}
}

func TestARefusedObligationsCallNeverReadsTheLedger(t *testing.T) {
	cases := map[string]struct {
		ctx  context.Context
		user string
		code codes.Code
	}{
		"empty user id":    {serviceCtx(internalScope), "", codes.InvalidArgument},
		"user":             {principalCtx("S", auth.TypeUser, internalScope), "S", codes.PermissionDenied},
		"admin":            {principalCtx("admin-1", auth.TypeUser, "admin", internalScope), "S", codes.PermissionDenied},
		"unscoped service": {serviceCtx(), "S", codes.PermissionDenied},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ledger := &scriptedObligations{InMemoryLedgerRepository: fake.NewInMemoryLedgerRepository()}
			res, err := newObligationsHandler(t, ledger).GetPayoutObligations(tc.ctx, &paymentv1.GetPayoutObligationsRequest{UserId: tc.user})
			if status.Code(err) != tc.code || res != nil {
				t.Fatalf("got %v, %v, want %v and no response", res, err, tc.code)
			}
			if len(ledger.calls) != 0 {
				t.Fatalf("ledger read with %+v", ledger.calls)
			}
		})
	}
}

func TestUnreadableObligationsAreAnErrorAndNeverZeros(t *testing.T) {
	ledgers := map[string]store.LedgerRepository{
		"the read fails": &scriptedObligations{
			InMemoryLedgerRepository: fake.NewInMemoryLedgerRepository(),
			err:                      errors.New("SQLSTATE 57P01 terminating connection"),
		},
		"the ledger cannot report obligations": fake.NewInMemoryLedgerRepository(),
	}
	for name, ledger := range ledgers {
		t.Run(name, func(t *testing.T) {
			res, err := newObligationsHandler(t, ledger).GetPayoutObligations(serviceCtx(internalScope), &paymentv1.GetPayoutObligationsRequest{UserId: "S"})
			if status.Code(err) != codes.Internal || res != nil {
				t.Fatalf("got %v, %v, want Internal and no response", res, err)
			}
			if strings.Contains(err.Error(), "SQLSTATE") {
				t.Fatalf("driver text reached the caller: %v", err)
			}
		})
	}
}
