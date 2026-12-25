package rpc_test

import (
	"context"
	"io/fs"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/flashsale"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/listing"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/sponsored"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription/paymentfake"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/voucher"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const outboxTable = "promotion_outbox"

const testIdem = "idem_fixture_01"

type recordingAudit struct {
	mu     sync.Mutex
	events []auditx.Event
	err    error
}

func (r *recordingAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
	return r.err
}

func (r *recordingAudit) got() []auditx.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]auditx.Event(nil), r.events...)
}

func (r *recordingAudit) requireNone(t *testing.T, what string) {
	t.Helper()
	if evs := r.got(); len(evs) != 0 {
		t.Fatalf("%s: wrote %d audit events, want 0: %+v", what, len(evs), evs)
	}
}

const listingPrice int64 = 100000

type ownedListings map[string]string

func (o ownedListings) GetListing(_ context.Context, req *listingv1.GetListingRequest, _ ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	seller, ok := o[req.GetId()]
	if !ok {
		return nil, status.Error(codes.NotFound, "not_found")
	}
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{Id: req.GetId(), SellerId: seller, Price: listingPrice}}, nil
}

func owned() ownedListings { return ownedListings{"l1": "seller-1", "l2": "seller-2"} }

func noVoucherEvent(context.Context, store.Voucher) (outbox.Row, error) { return outbox.Row{}, nil }

func noCampaignEvent(context.Context, store.FlashSaleCampaign) (outbox.Row, error) {
	return outbox.Row{}, nil
}

func campaignRow(store.FlashSaleCampaign) (outbox.Row, error) { return outbox.Row{}, nil }

func voucherRow(store.Voucher) (outbox.Row, error) { return outbox.Row{}, nil }

type rigOpts struct {
	listings     listing.Getter
	audit        auditx.Writer
	vouchers     store.VoucherRepository
	reservations store.ReservationRepository
	holds        func(*storefake.InMemoryFlashHoldRepository) store.FlashHoldRepository
	voucherEvent func(context.Context, store.Voucher) (outbox.Row, error)
	logger       *slog.Logger
	payment      *paymentfake.Charger
	flags        flags.Evaluator
	xu           *rpc.XuHandler
}

type rig struct {
	conn         *grpc.ClientConn
	vc           promotionv1.VoucherServiceClient
	fc           promotionv1.FlashSaleServiceClient
	sub          promotionv1.SubscriptionServiceClient
	ads          promotionv1.SponsoredServiceClient
	adRepo       *storefake.InMemoryAdCampaignRepository
	vouchers     store.VoucherRepository
	reservations store.ReservationRepository
	campaigns    *storefake.InMemoryFlashSaleRepository
	cf           *campaignFake
	holds        store.FlashHoldRepository
	voucherH     *rpc.VoucherHandler
	flashH       *rpc.FlashSaleHandler
	pay          *paymentfake.Charger
}

func startRig(t *testing.T, o rigOpts) *rig {
	t.Helper()
	if o.listings == nil {
		o.listings = owned()
	}
	if o.audit == nil {
		o.audit = &recordingAudit{}
	}
	if o.vouchers == nil {
		o.vouchers = storefake.NewInMemoryVoucherRepository()
	}
	if o.reservations == nil {
		o.reservations = storefake.NewInMemoryReservationRepositoryWithVouchers(o.vouchers)
	}
	if o.voucherEvent == nil {
		o.voucherEvent = noVoucherEvent
	}
	if o.logger == nil {
		o.logger = slog.New(slog.DiscardHandler)
	}
	gate := auditx.NewGate(o.audit, o.logger)

	campaigns := storefake.NewInMemoryFlashSaleRepository()
	memHolds := storefake.NewInMemoryFlashHoldRepository(campaigns)
	cf := newCampaignFake(campaigns)
	var holds store.FlashHoldRepository = memHolds
	if o.holds != nil {
		holds = o.holds(memHolds)
	}

	voucherSvc := voucher.New(o.vouchers, o.reservations, gate, o.voucherEvent, o.logger)
	flashSvc := flashsale.New(cf, holds, o.flags, o.listings, gate, noCampaignEvent, o.logger)
	if o.payment == nil {
		o.payment = paymentfake.New()
	}
	subSvc := subscription.New(storefake.NewInMemorySubscriptionRepository(), o.logger).WithPayment(o.payment)
	adRepo := storefake.NewInMemoryAdCampaignRepository()
	adSvc := sponsored.New(adRepo, o.listings, gate, o.logger).WithLimits(1000, 5000).WithMinBid(1)

	vh := rpc.NewVoucherHandler(voucherSvc, o.logger)
	fh := rpc.NewFlashSaleHandler(flashSvc, o.logger)
	sh := rpc.NewSubscriptionHandler(subSvc, o.logger)
	ah := rpc.NewSponsoredHandler(adSvc, o.logger)

	if o.xu == nil {
		o.xu = rpc.NewXuHandler(nil, 1, o.logger)
	}

	conn := serve(t, o.logger, vh, fh, sh, ah, o.xu)
	return &rig{
		conn:         conn,
		vc:           promotionv1.NewVoucherServiceClient(conn),
		fc:           promotionv1.NewFlashSaleServiceClient(conn),
		sub:          promotionv1.NewSubscriptionServiceClient(conn),
		ads:          promotionv1.NewSponsoredServiceClient(conn),
		adRepo:       adRepo,
		vouchers:     o.vouchers,
		reservations: o.reservations,
		campaigns:    campaigns,
		cf:           cf,
		holds:        holds,
		voucherH:     vh,
		flashH:       fh,
		pay:          o.payment,
	}
}

func serve(t *testing.T, logger *slog.Logger, vh *rpc.VoucherHandler, fh *rpc.FlashSaleHandler, sh *rpc.SubscriptionHandler, ah *rpc.SponsoredHandler, xh *rpc.XuHandler) *grpc.ClientConn {
	t.Helper()
	hl, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		t.Fatalf("healthx.New: %v", err)
	}
	srv := grpcx.NewServer(grpcx.ServerOptions{Logger: logger, Health: hl})
	rpc.Register(srv, vh, fh, sh, ah, xh)
	lis := bufconn.Listen(1024 * 1024)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func principalCtx(t *testing.T, id, typ string, scopes ...string) context.Context {
	t.Helper()
	md := metadata.New(map[string]string{
		"x-principal-id":     id,
		"x-principal-type":   typ,
		"x-principal-scopes": strings.Join(scopes, ","),
	})
	return metadata.NewOutgoingContext(t.Context(), md)
}

func authCtx(t *testing.T, id string, scopes ...string) context.Context {
	t.Helper()
	return principalCtx(t, id, "user", scopes...)
}

func adminCtx(t *testing.T) context.Context {
	t.Helper()
	return authCtx(t, "admin-1", "listing.write", "admin", "promotion.admin")
}

func sellerCtx(t *testing.T) context.Context {
	t.Helper()
	return authCtx(t, "seller-1", "listing.write")
}

func buyerCtx(t *testing.T) context.Context {
	t.Helper()
	return authCtx(t, "buyer-1", "listing.read")
}

func anonCtx(t *testing.T) context.Context {
	t.Helper()
	return principalCtx(t, "anonymous", "anonymous")
}

func orderSvcCtx(t *testing.T) context.Context {
	t.Helper()
	return principalCtx(t, "service-order", "service", "promotion.reserve")
}

func code(err error) codes.Code { return status.Code(err) }

func platformVoucher(code string, scope promotionv1.VoucherScope) *promotionv1.CreateVoucherRequest {
	return &promotionv1.CreateVoucherRequest{
		Code: code, Scope: scope, Quota: 5, DiscountValue: 10,
		DiscountType: promotionv1.DiscountType_DISCOUNT_TYPE_PERCENT,
	}
}

func newPostgres(t *testing.T) (*pgxpool.Pool, *outbox.Store) {
	t.Helper()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	sub, err := fs.Sub(store.Migrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	if err := migrate.Up(t.Context(), dsn, sub); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	ob, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		t.Fatalf("outbox store: %v", err)
	}
	return pool, ob
}

func outboxCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM `+outboxTable).Scan(&n); err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	return n
}

func newCreateReq(listingID string) *promotionv1.CreateCampaignRequest {
	return &promotionv1.CreateCampaignRequest{
		ListingId: listingID, SalePrice: 1000, StockCap: 5,
		StartsAt:       timestamppb.New(time.Now().Add(time.Hour)),
		EndsAt:         timestamppb.New(time.Now().Add(2 * time.Hour)),
		IdempotencyKey: testIdem,
	}
}
