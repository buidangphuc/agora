package app_test

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type acceptingAudit struct {
	auditv1.UnimplementedAuditServiceServer
}

func (acceptingAudit) WriteAuditEvent(context.Context, *auditv1.WriteAuditEventRequest) (*auditv1.WriteAuditEventResponse, error) {
	return &auditv1.WriteAuditEventResponse{}, nil
}

func startAudit(t *testing.T) string {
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

func callContext(t *testing.T, id, kind, scopes string) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return metadata.AppendToOutgoingContext(ctx, "x-principal-id", id, "x-principal-type", kind, "x-principal-scopes", scopes)
}

func settleCashReturn(t *testing.T, client orderv1.OrderServiceClient, orderID string) {
	t.Helper()
	created, err := client.CreateReturnRequest(userContext(t, "b"),
		&orderv1.CreateReturnRequestRequest{OrderId: orderID, Reason: "damaged", RefundAmount: 100000})
	if err != nil {
		t.Fatalf("request a return: %v", err)
	}
	id := created.GetReturnRequest().GetId()
	for _, d := range []orderv1.ReturnDecision{orderv1.ReturnDecision_RETURN_DECISION_APPROVE, orderv1.ReturnDecision_RETURN_DECISION_REFUND_NOW} {
		if _, err := client.DecideReturn(userContext(t, "s"),
			&orderv1.DecideReturnRequest{ReturnId: id, Decision: d}); err != nil {
			t.Fatalf("decide the return %v: %v", d, err)
		}
	}
	if _, err := client.ReportCashPaid(userContext(t, "s"), &orderv1.ReportCashPaidRequest{ReturnId: id}); err != nil {
		t.Fatalf("report the cash: %v", err)
	}
}

func TestRunRaisesASellerFlagAtTheFifthCashSettlementAndAnAdminDismissesIt(t *testing.T) {
	seed := newAppSeed(t)
	s := orderSettings(testkit.FreePort(t), seed.url, deadBroker)
	s.CodFlag = config.CodFlag{Window: "720h", MinOrders: 5, Percent: 20}
	s.Audit.Addr = startAudit(t)
	r := start(t, s)
	waitServing(t, r)
	client := orderv1.NewOrderServiceClient(r.conn)
	admin := callContext(t, "ops", "user", "cod_flag.view,cod_flag.decide")
	openFlags := func() []*orderv1.SellerCodFlag {
		t.Helper()
		res, err := client.ListSellerCodFlags(admin,
			&orderv1.ListSellerCodFlagsRequest{Status: orderv1.SellerCodFlagStatus_SELLER_COD_FLAG_STATUS_OPEN})
		if err != nil {
			t.Fatalf("list the open flags: %v", err)
		}
		return res.GetFlags()
	}

	for range 4 {
		settleCashReturn(t, client, seed.deliveredOrder(t, 1, store.OrderStatusShipped).ID)
	}
	if got := openFlags(); len(got) != 0 {
		t.Fatalf("flags after four settlements = %v, want none", got)
	}
	settleCashReturn(t, client, seed.deliveredOrder(t, 1, store.OrderStatusShipped).ID)
	got := openFlags()
	if len(got) != 1 || got[0].GetSellerId() != "s" || got[0].GetSettledCount() != 5 || len(got[0].GetSettledReturns()) != 5 {
		t.Fatalf("flags after five settlements = %v, want one of the seller with its 5 returns", got)
	}

	resolved, err := client.ResolveSellerCodFlag(admin, &orderv1.ResolveSellerCodFlagRequest{
		Id: got[0].GetId(), Outcome: orderv1.SellerCodFlagOutcome_SELLER_COD_FLAG_OUTCOME_DISMISSED, Note: "fresh food",
	})
	if err != nil || resolved.GetFlag().GetStatus() != orderv1.SellerCodFlagStatus_SELLER_COD_FLAG_STATUS_RESOLVED {
		t.Fatalf("dismiss the flag: %v, %v", resolved, err)
	}
	if left := openFlags(); len(left) != 0 {
		t.Fatalf("flags after the dismissal = %v, want none", left)
	}
}

func TestRunAnswersTheMoneyOfAPendingOrderToPayment(t *testing.T) {
	seed := newAppSeed(t)
	o := seed.order(t, 1)
	r := start(t, orderSettings(testkit.FreePort(t), seed.url, deadBroker))
	waitServing(t, r)

	res, err := orderv1.NewOrderServiceClient(r.conn).ListOrderMoney(callContext(t, "service-payment", "service", "order.read,order.internal.read"),
		&orderv1.ListOrderMoneyRequest{OrderIds: []string{o.ID}})
	if err != nil {
		t.Fatalf("list the order money: %v", err)
	}
	if got := res.GetOrders(); len(got) != 1 || got[0].GetOrderId() != o.ID ||
		got[0].GetStatus() != orderv1.OrderStatus_ORDER_STATUS_PENDING || got[0].GetPaidOnline() {
		t.Fatalf("money = %v, want the pending order %s that nobody paid online", got, o.ID)
	}
}
