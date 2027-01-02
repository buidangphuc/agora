package rpc_test

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const feeSeller = "seller-fee-1"

type feeEnv struct {
	h      *rpc.Handler
	ledger store.LedgerRepository
	settle store.SettlementLedger
	seq    int
	book   func(books.Batch) error
}

func feePool(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newFeeEnv(ctx context.Context, t *testing.T, backend string) *feeEnv {
	t.Helper()
	st := newStores()
	var ledger store.LedgerRepository = st.ledger
	var wallets store.WalletRepository = st.wallets
	settle := st.settlement
	book := func(b books.Batch) error { _, err := st.ledger.Book(b); return err }
	if backend == "postgres" {
		pool := feePool(ctx, t)
		ledger, wallets = store.NewPostgresLedgerRepository(pool), store.NewPostgresWalletRepository(pool, storetest.Money(pool))
		settle = storetest.PostgresLedger(pool)
		book = func(b books.Batch) error { return storetest.Write(ctx, pool, b) }
	}
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{}}
	svc, err := payment.NewService(st.payRepo, wallets, orders, discardLogger(), st.writer, st.attempts, ledger, settle,
		payment.WithProvider(fixtureProvider()))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return &feeEnv{h: newHandler(t, svc, permissiveAudit), ledger: ledger, settle: settle, book: book}
}

func (e *feeEnv) seedHeld(ctx context.Context, t *testing.T, amount int64) string {
	t.Helper()
	e.seq++
	order := fmt.Sprintf("seed-order-%d", e.seq)
	if err := e.book(storetest.Sale(order, feeSeller, amount)); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return order
}

func (e *feeEnv) seed(ctx context.Context, t *testing.T, amount int64) {
	t.Helper()
	if err := e.settle.ReleaseOrder(ctx, e.seedHeld(ctx, t, amount), feeSeller, time.Now()); err != nil {
		t.Fatalf("release: %v", err)
	}
}

func feeServiceCtx(parent context.Context, scopes ...string) context.Context {
	return auth.WithPrincipal(parent, auth.Principal{ID: "svc-promotion", Type: auth.TypeService, Scopes: scopes})
}

func svcCtx(parent context.Context) context.Context { return feeServiceCtx(parent, "payment:write") }

func feeSellerCtx(parent context.Context) context.Context {
	return auth.WithPrincipal(parent, auth.Principal{ID: feeSeller, Type: auth.TypeUser, Scopes: []string{"payment:read", "payment:write", "listing.write"}})
}

func feeReq(amount int64, ref string) *paymentv1.ChargeSellerFeeRequest {
	return &paymentv1.ChargeSellerFeeRequest{
		SellerId: feeSeller, Amount: amount,
		Kind: paymentv1.SellerFeeKind_SELLER_FEE_KIND_SUBSCRIPTION, ReferenceId: ref,
	}
}

func (e *feeEnv) balance(ctx context.Context, t *testing.T) int64 {
	t.Helper()
	b, err := e.h.GetWalletBalance(feeSellerCtx(ctx), &paymentv1.GetWalletBalanceRequest{})
	if err != nil {
		t.Fatalf("GetWalletBalance: %v", err)
	}
	return b.GetBalance()
}

func (e *feeEnv) feeEntries(ctx context.Context, t *testing.T) []*paymentv1.WalletEntry {
	t.Helper()
	res, err := e.h.ListLedgerEntries(feeSellerCtx(ctx), &paymentv1.ListLedgerEntriesRequest{Page: &commonv1.PageRequest{PageSize: 100}})
	if err != nil {
		t.Fatalf("ListLedgerEntries: %v", err)
	}
	var out []*paymentv1.WalletEntry
	for _, en := range res.GetEntries() {
		if en.GetEntryType() == paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_SUBSCRIPTION_FEE {
			out = append(out, en)
		}
	}
	return out
}

func feeBackends() []string { return []string{"memory", "postgres"} }

// seller-fee-charge req1: A fee is debited from the wallet; Replaying a reference books
// nothing; Concurrent charges of one reference book once; A replay still succeeds after the
// balance dropped; Reusing a reference with a different amount is rejected.
// req2: A fee above the balance is refused.
func TestChargeSellerFee(t *testing.T) {
	base := t.Context()
	ctx := svcCtx(base)
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			t.Run("A fee is debited from the wallet", func(t *testing.T) {
				e := newFeeEnv(base, t, backend)
				e.seed(base, t, 500000)
				res, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
				if err != nil {
					t.Fatalf("ChargeSellerFee: %v", err)
				}
				if !res.GetCreated() || res.GetEntryId() == "" {
					t.Fatalf("want created with entry id, got %+v", res)
				}
				fees := e.feeEntries(base, t)
				if len(fees) != 1 || fees[0].GetAmount() != -199000 || fees[0].GetEntryStatus() != paymentv1.WalletEntryStatus_WALLET_ENTRY_STATUS_COMPLETED ||
					fees[0].GetId() != res.GetEntryId()+"/SUBSCRIPTION_FEE" || fees[0].GetReferenceId() != "sub:a:1" {
					t.Fatalf("fee entries: %+v", fees)
				}
				if got := e.balance(base, t); got != 301000 {
					t.Fatalf("balance: want 301000, got %d", got)
				}
			})

			t.Run("Replaying a reference books nothing", func(t *testing.T) {
				e := newFeeEnv(base, t, backend)
				e.seed(base, t, 500000)
				first, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
				if err != nil {
					t.Fatal(err)
				}
				again, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
				if err != nil {
					t.Fatalf("replay: %v", err)
				}
				if again.GetCreated() || again.GetEntryId() != first.GetEntryId() {
					t.Fatalf("replay: want created=false id %s, got %+v", first.GetEntryId(), again)
				}
				if n := len(e.feeEntries(base, t)); n != 1 {
					t.Fatalf("want 1 fee entry, got %d", n)
				}
				if got := e.balance(base, t); got != 301000 {
					t.Fatalf("balance: want 301000, got %d", got)
				}
			})

			t.Run("Concurrent charges of one reference book once", func(t *testing.T) {
				e := newFeeEnv(base, t, backend)
				e.seed(base, t, 500000)
				const workers = 8
				var wg sync.WaitGroup
				var mu sync.Mutex
				created, replays := 0, 0
				for i := 0; i < workers; i++ {
					wg.Add(1)
					go func() {
						defer wg.Done()
						res, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:conc"))
						mu.Lock()
						defer mu.Unlock()
						switch {
						case err != nil:
							t.Errorf("concurrent charge: %v", err)
						case res.GetCreated():
							created++
						default:
							replays++
						}
					}()
				}
				wg.Wait()
				if created != 1 || replays != workers-1 {
					t.Fatalf("want 1 created and %d replays, got %d and %d", workers-1, created, replays)
				}
				fees := e.feeEntries(base, t)
				if len(fees) != 1 || fees[0].GetAmount() != -199000 {
					t.Fatalf("fee entries: %+v", fees)
				}
			})

			t.Run("A replay still succeeds after the balance dropped", func(t *testing.T) {
				e := newFeeEnv(base, t, backend)
				e.seed(base, t, 300000)
				first, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := e.h.RequestPayout(feeSellerCtx(base), bankReq("", 101000)); err != nil {
					t.Fatalf("payout: %v", err)
				}
				if got := e.balance(base, t); got != 0 {
					t.Fatalf("balance before replay: want 0, got %d", got)
				}
				again, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
				if err != nil {
					t.Fatalf("replay after balance dropped: %v", err)
				}
				if again.GetCreated() || again.GetEntryId() != first.GetEntryId() {
					t.Fatalf("replay: want created=false id %s, got %+v", first.GetEntryId(), again)
				}
			})

			t.Run("Reusing a reference with a different amount is rejected", func(t *testing.T) {
				e := newFeeEnv(base, t, backend)
				e.seed(base, t, 500000)
				if _, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1")); err != nil {
					t.Fatal(err)
				}
				_, err := e.h.ChargeSellerFee(ctx, feeReq(99000, "sub:a:1"))
				if status.Code(err) != codes.AlreadyExists {
					t.Fatalf("want AlreadyExists, got %v", err)
				}
				fees := e.feeEntries(base, t)
				if len(fees) != 1 || fees[0].GetAmount() != -199000 {
					t.Fatalf("fee entries: %+v", fees)
				}
				if got := e.balance(base, t); got != 301000 {
					t.Fatalf("balance: want 301000, got %d", got)
				}
			})

			t.Run("A fee above the balance is refused", func(t *testing.T) {
				e := newFeeEnv(base, t, backend)
				e.seed(base, t, 100000)
				_, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
				if status.Code(err) != codes.FailedPrecondition {
					t.Fatalf("want FailedPrecondition, got %v", err)
				}
				if n := len(e.feeEntries(base, t)); n != 0 {
					t.Fatalf("want no fee entry, got %d", n)
				}
				if got := e.balance(base, t); got != 100000 {
					t.Fatalf("balance: want 100000, got %d", got)
				}
			})
		})
	}
}

func TestChargeSellerFeeFromHeldMoney(t *testing.T) {
	base := t.Context()
	ctx := svcCtx(base)
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(base, t, backend)
			e.seed(base, t, 50000)
			e.seedHeld(base, t, 250000)
			res, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
			if err != nil || !res.GetCreated() {
				t.Fatalf("want created, got %+v err=%v", res, err)
			}
			if got := e.balance(base, t); got != 101000 {
				t.Fatalf("balance: want 101000, got %d", got)
			}
		})
	}
}

func TestAFeeLeavesARequestedPayoutAlone(t *testing.T) {
	base := t.Context()
	ctx := svcCtx(base)
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(base, t, backend)
			e.seed(base, t, 300000)
			if _, err := e.h.RequestPayout(feeSellerCtx(base), bankReq("", 200000)); err != nil {
				t.Fatalf("payout: %v", err)
			}
			_, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1"))
			if status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("want FailedPrecondition, got %v", err)
			}
			if got := e.balance(base, t); got != 100000 {
				t.Fatalf("balance: want 100000, got %d", got)
			}
		})
	}
}

// seller-fee-charge req2: Concurrent fees and payouts cannot overdraw.
func TestChargeSellerFeeConcurrentWithPayout(t *testing.T) {
	base := t.Context()
	ctx := svcCtx(base)
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(base, t, backend)
			e.seed(base, t, 300000)

			var wg sync.WaitGroup
			var mu sync.Mutex
			ok, refused := 0, 0
			record := func(err error) {
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					ok++
				case status.Code(err) == codes.FailedPrecondition:
					refused++
				default:
					t.Errorf("unexpected error: %v", err)
				}
			}
			for i := 0; i < 4; i++ {
				wg.Add(2)
				go func(i int) {
					defer wg.Done()
					_, err := e.h.ChargeSellerFee(ctx, feeReq(100000, fmt.Sprintf("sub:conc:%d", i)))
					record(err)
				}(i)
				go func(i int) {
					defer wg.Done()
					_, err := e.h.RequestPayout(feeSellerCtx(base), bankReq("", 100000))
					record(err)
				}(i)
			}
			wg.Wait()

			if ok > 3 || ok+refused != 8 {
				t.Fatalf("want at most 3 successes of 8, got ok=%d refused=%d", ok, refused)
			}
			bal, err := e.ledger.Balance(base, feeSeller)
			if err != nil {
				t.Fatal(err)
			}
			entries, _, err := e.ledger.ListEntries(base, feeSeller, 0, 100)
			if err != nil {
				t.Fatal(err)
			}
			var sum int64
			for _, en := range entries {
				sum += en.Amount
			}
			if bal < 0 || sum != bal || bal != 300000-int64(ok)*100000 {
				t.Fatalf("balance %d, ledger sum %d, successes %d", bal, sum, ok)
			}
			for _, en := range entries {
				if en.Type == "SUBSCRIPTION_FEE" && !strings.HasPrefix(en.ReferenceID, "sub:conc:") {
					t.Fatalf("unexpected fee reference %q", en.ReferenceID)
				}
			}
		})
	}
}

// seller-fee-charge req3: A zero or negative amount is rejected; The reserved ad-spend kind is
// rejected; A missing reference or seller is rejected; A reference of 65 characters is
// rejected and 64 is accepted.
func TestChargeSellerFeeValidation(t *testing.T) {
	base := t.Context()
	ctx := svcCtx(base)
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(base, t, backend)
			e.seed(base, t, 500000)

			rejected := []struct {
				name string
				req  *paymentv1.ChargeSellerFeeRequest
			}{
				{"A zero amount is rejected", feeReq(0, "sub:v:zero")},
				{"A negative amount is rejected", feeReq(-1, "sub:v:neg")},
				{"The reserved ad-spend kind is rejected", &paymentv1.ChargeSellerFeeRequest{
					SellerId: feeSeller, Amount: 1000, Kind: paymentv1.SellerFeeKind_SELLER_FEE_KIND_AD_SPEND, ReferenceId: "sub:v:ad",
				}},
				{"An unspecified kind is rejected", &paymentv1.ChargeSellerFeeRequest{
					SellerId: feeSeller, Amount: 1000, Kind: paymentv1.SellerFeeKind_SELLER_FEE_KIND_UNSPECIFIED, ReferenceId: "sub:v:unspec",
				}},
				{"A missing reference is rejected", feeReq(1000, "")},
				{"A missing seller is rejected", &paymentv1.ChargeSellerFeeRequest{
					SellerId: "", Amount: 1000, Kind: paymentv1.SellerFeeKind_SELLER_FEE_KIND_SUBSCRIPTION, ReferenceId: "sub:v:noseller",
				}},
				{"A reference of 65 characters is rejected", feeReq(1000, strings.Repeat("r", 65))},
			}
			for _, tc := range rejected {
				t.Run(tc.name, func(t *testing.T) {
					_, err := e.h.ChargeSellerFee(ctx, tc.req)
					if status.Code(err) != codes.InvalidArgument {
						t.Fatalf("want InvalidArgument, got %v", err)
					}
				})
			}
			if n := len(e.feeEntries(base, t)); n != 0 {
				t.Fatalf("rejected requests must write nothing, got %d fee entries", n)
			}
			if got := e.balance(base, t); got != 500000 {
				t.Fatalf("balance: want 500000, got %d", got)
			}

			t.Run("A reference of 64 characters is accepted", func(t *testing.T) {
				ref := strings.Repeat("r", 64)
				res, err := e.h.ChargeSellerFee(ctx, feeReq(1000, ref))
				if err != nil || !res.GetCreated() {
					t.Fatalf("want created, got %+v err=%v", res, err)
				}
				fees := e.feeEntries(base, t)
				if len(fees) != 1 || fees[0].GetReferenceId() != ref {
					t.Fatalf("fee entries: %+v", fees)
				}
			})
		})
	}
}

// seller-fee-charge req4: A seller cannot charge a fee; An admin cannot charge a fee; An
// unauthenticated call is rejected. The principal check precedes validation, and nothing is
// written on denial.
func TestChargeSellerFeeAuthz(t *testing.T) {
	base := t.Context()
	cases := []struct {
		name string
		ctx  context.Context
		req  *paymentv1.ChargeSellerFeeRequest
		want codes.Code
	}{
		{"A seller cannot charge a fee", feeSellerCtx(base), feeReq(1000, "sub:z:seller"), codes.PermissionDenied},
		{"An admin cannot charge a fee", auth.WithPrincipal(base, auth.Principal{ID: "admin-1", Type: auth.TypeUser, Scopes: []string{"payment:write", "admin"}}), feeReq(1000, "sub:z:admin"), codes.PermissionDenied},
		{"A seller with an invalid request is denied before validation", feeSellerCtx(base), feeReq(0, ""), codes.PermissionDenied},
		{"A service without scopes cannot charge a fee", feeServiceCtx(base), feeReq(1000, "sub:z:svc"), codes.PermissionDenied},
		{"A service that may only read payments cannot charge a fee", feeServiceCtx(base, "payment.internal.read", "payment:read"), feeReq(1000, "sub:z:reader"), codes.PermissionDenied},
		{"A service of another domain cannot charge a fee", feeServiceCtx(base, "order.read"), feeReq(1000, "sub:z:order"), codes.PermissionDenied},
		{"An unauthenticated call is rejected", base, feeReq(1000, "sub:z:anon"), codes.Unauthenticated},
		{"A gateway anonymous principal is rejected", auth.WithPrincipal(base, auth.Principal{ID: "anonymous", Type: auth.TypeAnonymous}), feeReq(1000, "sub:z:anon2"), codes.Unauthenticated},
	}
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(base, t, backend)
			e.seed(base, t, 500000)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					_, err := e.h.ChargeSellerFee(tc.ctx, tc.req)
					if status.Code(err) != tc.want {
						t.Fatalf("want %v, got %v", tc.want, err)
					}
				})
			}
			if n := len(e.feeEntries(base, t)); n != 0 {
				t.Fatalf("denied calls must write nothing, got %d fee entries", n)
			}
			if got := e.balance(base, t); got != 500000 {
				t.Fatalf("balance: want 500000, got %d", got)
			}
		})
	}
}

func TestChargeSellerFeeUnpayableAmountTellsWhetherBooked(t *testing.T) {
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			base := t.Context()
			ctx := svcCtx(base)
			e := newFeeEnv(base, t, backend)
			e.seed(base, t, 500000)
			if _, err := e.h.ChargeSellerFee(ctx, feeReq(math.MaxInt64, "sub:a:1:plan_pro")); status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("free reference: want FailedPrecondition, got %v", err)
			}
			if _, err := e.h.ChargeSellerFee(ctx, feeReq(199000, "sub:a:1:plan_pro")); err != nil {
				t.Fatal(err)
			}
			if _, err := e.h.ChargeSellerFee(ctx, feeReq(math.MaxInt64, "sub:a:1:plan_pro")); status.Code(err) != codes.AlreadyExists {
				t.Fatalf("booked reference: want AlreadyExists, got %v", err)
			}
			if fees, got := e.feeEntries(base, t), e.balance(base, t); len(fees) != 1 || got != 301000 {
				t.Fatalf("fees %+v balance %d, want one fee and 301000", fees, got)
			}
		})
	}
}

func TestChargeSellerFeeReferenceBookedForAnotherSellerIsAConflict(t *testing.T) {
	const other = "seller-fee-2"
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			e := newFeeEnv(ctx, t, backend)
			e.seed(ctx, t, 500000)
			if err := e.book(storetest.Sale("seed-other", other, 500000)); err != nil {
				t.Fatal(err)
			}
			if _, err := e.h.ChargeSellerFee(svcCtx(ctx), feeReq(199000, "sub:a:1")); err != nil {
				t.Fatal(err)
			}
			req := feeReq(199000, "sub:a:1")
			req.SellerId = other
			res, err := e.h.ChargeSellerFee(svcCtx(ctx), req)
			if status.Code(err) != codes.AlreadyExists || res != nil {
				t.Fatalf("want AlreadyExists without an entry, got %+v err=%v", res, err)
			}
			entries, _, err := e.ledger.ListEntries(ctx, other, 0, 100)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Amount != 500000 {
				t.Fatalf("the other seller's ledger changed: %+v", entries)
			}
			if fees, got := e.feeEntries(ctx, t), e.balance(ctx, t); len(fees) != 1 || got != 301000 {
				t.Fatalf("fees %+v balance %d, want one fee and 301000", fees, got)
			}
		})
	}
}

func TestAFeeAboveTheBalanceSaysTheBalance(t *testing.T) {
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(t.Context(), t, backend)
			e.seed(t.Context(), t, 500)
			_, err := e.h.ChargeSellerFee(svcCtx(t.Context()), feeReq(501, "sub:facts:1"))
			wantRefusal(t, "above the balance", err, codes.FailedPrecondition, "INSUFFICIENT_BALANCE")
			if got := factsOf(err)["balance"]; got != "500" {
				t.Errorf("balance = %q", got)
			}
		})
	}
}
