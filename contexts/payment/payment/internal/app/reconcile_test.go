package app_test

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/app"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type noOrders struct {
	orderv1.UnimplementedOrderServiceServer
}

func (noOrders) ListOrderMoney(context.Context, *orderv1.ListOrderMoneyRequest) (*orderv1.ListOrderMoneyResponse, error) {
	return &orderv1.ListOrderMoneyResponse{}, nil
}

func TestReconcileRunsWithTheLoginOfTheService(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(srv, noOrders{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	url := migratedURL(t)
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	payments := store.NewPostgresPaymentRepository(pool)
	paid, err := payments.CreateTransaction(t.Context(), store.PaymentTransaction{OrderID: "o1", BuyerID: "b", Amount: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payments.UpdateTransactionStatus(t.Context(), paid.ID, store.PaymentStatusPaid, "ref"); err != nil {
		t.Fatal(err)
	}
	s := paySettings(0, url, deadBroker)
	s.Upstream.OrderAddr = lis.Addr().String()
	day := func(offset int) string { return time.Now().AddDate(0, 0, offset).Format("2006-01-02") }
	var out bytes.Buffer
	if err := app.Reconcile(t.Context(), s, []string{"-from", day(-1), "-to", day(1)}, &out); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if !strings.Contains(out.String(), "payment_order") {
		t.Errorf("output = %q, want the payment without an order", out.String())
	}
	if n := countRows(t, url, "reconciliation_items"); n == 0 {
		t.Error("no item is stored")
	}
}
