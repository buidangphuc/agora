package rpc_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	internalScope = "payment.internal.read"
	maskText      = "Đã xóa"
)

type obligationsRig struct {
	t    *testing.T
	pool *pgxpool.Pool
	h    *rpc.Handler
}

func newObligationsRig(t *testing.T) *obligationsRig {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	ob, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := payment.NewService(
		store.NewPostgresPaymentRepository(pool), store.NewPostgresWalletRepository(pool, storetest.Money(pool)),
		&mockOrderClient{}, discardLogger(), store.NewPgTxWriter(pool, ob), store.NewPgAttemptStore(pool, ob, events.UndoAnswerRow, storetest.Money(pool)),
		store.NewPostgresLedgerRepository(pool), storetest.PostgresLedger(pool),
		payment.WithProvider(fixtureProvider()))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return &obligationsRig{t: t, pool: pool, h: newHandler(t, svc, permissiveAudit)}
}

func (r *obligationsRig) exec(sql string, args ...any) {
	r.t.Helper()
	if _, err := r.pool.Exec(context.Background(), sql, args...); err != nil {
		r.t.Fatalf("exec: %v", err)
	}
}

func (r *obligationsRig) write(batches ...books.Batch) {
	r.t.Helper()
	if err := storetest.Write(context.Background(), r.pool, batches...); err != nil {
		r.t.Fatal(err)
	}
}

func (r *obligationsRig) payout(id, seller string, amount int64, payoutStatus int) {
	r.t.Helper()
	r.write(books.PayoutBatch(id, seller, amount))
	r.exec(`INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, transfer_code, approved_at, paid_at, reject_reason)
		VALUES ($1,$2,$3,'VCB','0123456789','NGUYEN VAN A',$4::int, CASE WHEN $4::int IN (2, 3) THEN 'AGR' || upper(left(replace(gen_random_uuid()::text, '-', ''), 12)) ELSE '' END, CASE WHEN $4::int IN (2, 3) THEN now() END, CASE WHEN $4::int = 3 THEN now() END, CASE WHEN $4::int = 4 THEN 'other' ELSE '' END)`, id, seller, amount, payoutStatus)
}

func (r *obligationsRig) released(id, seller string, amount int64) {
	r.t.Helper()
	if err := storetest.Released(context.Background(), r.pool, "o-"+id, seller, amount); err != nil {
		r.t.Fatal(err)
	}
}

func (r *obligationsRig) seedPAY1() {
	r.released("c-old", "S", 300000)
	r.write(storetest.Sale("o-new", "S", 200000))
	r.payout("p-1", "S", 50000, 1)
	r.payout("p-2", "S", 50000, 1)
}

func serviceCtx(scopes ...string) context.Context {
	return principalCtx("svc-identity", auth.TypeService, scopes...)
}

func (r *obligationsRig) call(ctx context.Context, user string) (*paymentv1.GetPayoutObligationsResponse, error) {
	return r.h.GetPayoutObligations(ctx, &paymentv1.GetPayoutObligationsRequest{UserId: user})
}

func TestGetPayoutObligationsReportsMoney(t *testing.T) {
	// PAY-1
	r := newObligationsRig(t)
	r.seedPAY1()
	res, err := r.call(serviceCtx(internalScope), "S")
	if err != nil {
		t.Fatalf("PAY-1 unexpected error: %v", err)
	}
	if res.GetAvailableBalance() != 200000 || res.GetHeldBalance() != 200000 || res.GetPendingPayouts() != 2 {
		t.Fatalf("PAY-1 got %v, want available 200000 held 200000 pending 2", res)
	}
}

func TestGetPayoutObligationsUnknownUserReadsZeros(t *testing.T) {
	// PAY-2
	r := newObligationsRig(t)
	res, err := r.call(serviceCtx(internalScope), "buyer-without-wallet")
	if err != nil {
		t.Fatalf("PAY-2 unexpected error: %v", err)
	}
	if res.GetAvailableBalance() != 0 || res.GetHeldBalance() != 0 || res.GetPendingPayouts() != 0 {
		t.Fatalf("PAY-2 got %v, want zeros", res)
	}
}

func TestGetPayoutObligationsOtherSellerNotIncluded(t *testing.T) {
	// PAY-5
	r := newObligationsRig(t)
	r.released("c-s", "S", 100000)
	r.write(storetest.Sale("o-t", "T", 900000))
	res, err := r.call(serviceCtx(internalScope), "S")
	if err != nil {
		t.Fatal(err)
	}
	if res.GetAvailableBalance() != 100000 || res.GetHeldBalance() != 0 {
		t.Fatalf("PAY-5 got %v, want available 100000 held 0", res)
	}
}

func TestGetPayoutObligationsRejectsEmptyUserID(t *testing.T) {
	// PAY-6
	r := newObligationsRig(t)
	_, err := r.call(serviceCtx(internalScope), "")
	if got := status.Code(err); got != codes.InvalidArgument {
		t.Fatalf("PAY-6 code = %v (%v), want InvalidArgument", got, err)
	}
}

func TestGetPayoutObligationsRefusesCallers(t *testing.T) {
	r := newObligationsRig(t)
	r.seedPAY1()
	cases := []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"PAY-7 user principal", principalCtx("S", auth.TypeUser, "seller", "listing.write", internalScope), codes.PermissionDenied},
		{"PAY-7 admin user principal", principalCtx("admin-1", auth.TypeUser, "admin"), codes.PermissionDenied},
		{"PAY-8 service without the scope", serviceCtx("order.read"), codes.PermissionDenied},
		{"PAY-8 service with no scopes", serviceCtx(), codes.PermissionDenied},
		{"PAY-9 anonymous principal", principalCtx("anonymous", auth.TypeAnonymous), codes.Unauthenticated},
		{"PAY-9 no principal", context.Background(), codes.Unauthenticated},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := r.call(c.ctx, "S")
			if got := status.Code(err); got != c.want {
				t.Fatalf("code = %v (%v), want %v", got, err, c.want)
			}
			if res != nil {
				t.Fatalf("a refused call returned balances: %v", res)
			}
		})
	}
}

func TestGetPayoutObligationsStoreFailure(t *testing.T) {
	// PAY-11
	r := newObligationsRig(t)
	r.seedPAY1()
	r.pool.Close()
	res, err := r.call(serviceCtx(internalScope), "S")
	if err == nil || status.Code(err) == codes.OK {
		t.Fatalf("PAY-11 err = %v, want a non-OK status", err)
	}
	if res != nil {
		t.Fatalf("PAY-11 failure carried balances: %v", res)
	}
}

func TestGetPayoutObligationsOverGRPC(t *testing.T) {
	// PAY-9 through the real interceptor chain
	r := newObligationsRig(t)
	r.seedPAY1()
	client := startServer(t, r.h)
	if _, err := client.GetPayoutObligations(context.Background(), &paymentv1.GetPayoutObligationsRequest{UserId: "S"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("PAY-9 over gRPC code = %v, want Unauthenticated", status.Code(err))
	}
}

func TestListPayoutHistoryShowsMaskAfterErasure(t *testing.T) {
	// PER-8
	r := newObligationsRig(t)
	r.seedPAY1()
	if err := store.NewPostgresWalletRepository(r.pool, storetest.Money(r.pool)).EraseSellerPayouts(context.Background(), "S"); err != nil {
		t.Fatalf("erase: %v", err)
	}
	res, err := r.h.ListPayoutHistory(principalCtx("admin-1", auth.TypeUser, staffperm.PayoutView), &paymentv1.ListPayoutHistoryRequest{SellerId: "S"})
	if err != nil {
		t.Fatalf("PER-8 ListPayoutHistory: %v", err)
	}
	if len(res.GetPayouts()) != 2 {
		t.Fatalf("PER-8 history entries = %d, want 2", len(res.GetPayouts()))
	}
	for _, p := range res.GetPayouts() {
		if p.GetAccountNumber() != maskText || p.GetAccountName() != maskText {
			t.Errorf("PER-8 %s shows %q / %q, want the mask", p.GetId(), p.GetAccountNumber(), p.GetAccountName())
		}
		if p.GetAmount() != 50000 {
			t.Errorf("PER-8 %s amount = %d, want 50000", p.GetId(), p.GetAmount())
		}
	}
}
