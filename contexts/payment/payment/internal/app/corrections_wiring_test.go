package app_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type acceptingAudit struct {
	auditv1.UnimplementedAuditServiceServer
}

func (acceptingAudit) WriteAuditEvent(context.Context, *auditv1.WriteAuditEventRequest) (*auditv1.WriteAuditEventResponse, error) {
	return &auditv1.WriteAuditEventResponse{}, nil
}

func auditAddr(t *testing.T) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	auditv1.RegisterAuditServiceServer(srv, acceptingAudit{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return lis.Addr().String()
}

func TestTheRunningServiceCorrectsAWallet(t *testing.T) {
	url := migratedURL(t)
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := storetest.Write(context.Background(), pool, storetest.Sale("order-1", "seller-1", 1000)); err != nil {
		t.Fatal(err)
	}
	s := paySettings(testkit.FreePort(t), url, testkit.Redpanda(t))
	s.Upstream.AuditAddr = auditAddr(t)
	r := start(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-principal-id", "staff-1", "x-principal-type", "user", "x-principal-scopes", "wallet.adjust,wallet.view")
	client := paymentv1.NewPaymentServiceClient(r.conn)
	made, err := client.CreateAdjustment(ctx, &paymentv1.CreateAdjustmentRequest{
		SellerId: "seller-1", Amount: -1500, Reason: paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING,
		IdempotencyKey: "k1", ExpectedBalance: proto.Int64(1000),
		Target: &paymentv1.CreateAdjustmentRequest_CorrectsBatchId{CorrectsBatchId: "sale:order-1"},
	})
	if err != nil {
		t.Fatalf("CreateAdjustment: %v", err)
	}
	if made.GetAdjustment().GetOrderId() != "order-1" {
		t.Errorf("adjustment %v", made)
	}
	debts, err := client.ListSellerDebts(ctx, &paymentv1.ListSellerDebtsRequest{})
	if err != nil {
		t.Fatalf("ListSellerDebts: %v", err)
	}
	if len(debts.GetDebts()) != 1 || debts.GetDebts()[0].GetAmount() != 500 {
		t.Errorf("debts %v", debts)
	}
}
