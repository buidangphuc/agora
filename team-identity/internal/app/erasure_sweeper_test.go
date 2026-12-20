package app

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"
	orderv1 "github.com/buidangphuc/team-identity/generated/platform/order/v1"
	paymentv1 "github.com/buidangphuc/team-identity/generated/platform/payment/v1"
)

type fakeOrderObligations struct {
	orderv1.UnimplementedOrderServiceServer
	open atomic.Int32
}

func (f *fakeOrderObligations) GetUserObligations(context.Context, *orderv1.GetUserObligationsRequest) (*orderv1.GetUserObligationsResponse, error) {
	return &orderv1.GetUserObligationsResponse{OpenBuyerOrders: f.open.Load()}, nil
}

type fakePaymentObligations struct {
	paymentv1.UnimplementedPaymentServiceServer
}

func (fakePaymentObligations) GetPayoutObligations(context.Context, *paymentv1.GetPayoutObligationsRequest) (*paymentv1.GetPayoutObligationsResponse, error) {
	return &paymentv1.GetPayoutObligationsResponse{}, nil
}

func startObligations(t testing.TB, order *fakeOrderObligations) (orderAddr, paymentAddr string) {
	t.Helper()
	serve := func(register func(*grpc.Server)) string {
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := grpc.NewServer()
		register(srv)
		go func() { _ = srv.Serve(lis) }()
		t.Cleanup(srv.Stop)
		return lis.Addr().String()
	}
	orderAddr = serve(func(s *grpc.Server) { orderv1.RegisterOrderServiceServer(s, order) })
	paymentAddr = serve(func(s *grpc.Server) { paymentv1.RegisterPaymentServiceServer(s, fakePaymentObligations{}) })
	return orderAddr, paymentAddr
}

// Scenario: identity.account-deletion-due-account-is-erased (sweeper wired in cmd/app, runs at start)
func TestErasureSweeperRunsAtStart(t *testing.T) {
	url := migratedURL(t)
	execSQL(t, url, `INSERT INTO users (id, username, password_hash, roles, deletion_requested_at, erase_after) VALUES ('u-erase', 'former-user', 'h', '{buyer}', now() - interval '49 hours', now() - interval '1 hour')`)
	execSQL(t, url, `INSERT INTO users (id, username, password_hash, roles, deletion_requested_at, erase_after) VALUES ('u-wait', 'waiting-user', 'h', '{buyer}', now(), now() + interval '48 hours')`)
	s := newSettings(t, url, deadBroker)
	s.Upstream.OrderAddr, s.Upstream.PaymentAddr = startObligations(t, &fakeOrderObligations{})
	s.AccountDeletion.CancelWindow = 48 * time.Hour
	s.AccountDeletion.SweepInterval = time.Hour
	r := start(t, s)
	waitLive(t, r.conn, r.done)

	c := dial(t, url)
	testkit.Eventually(t, 5*time.Second, func() bool {
		var st string
		if err := c.QueryRow(context.Background(), `SELECT status FROM users WHERE id = 'u-erase'`).Scan(&st); err != nil {
			return false
		}
		return st == "deleted"
	})
	if n := queryInt(t, url, `SELECT count(*) FROM identity_outbox_events WHERE event_type = 'platform.identity.v1.UserErased' AND aggregate_id = 'u-erase'`); n != 1 {
		t.Fatalf("UserErased rows for erased user = %d, want 1", n)
	}
	if st := queryString(t, url, `SELECT status FROM users WHERE id = 'u-wait'`); st == "deleted" {
		t.Fatal("not-yet-due account was erased")
	}
}
