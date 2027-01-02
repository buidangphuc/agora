package rpc_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/objects"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/rpc"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

const (
	ha   = identityv1.Province_PROVINCE_HA_NOI
	ward = "00004"
)

type audit struct {
	mu     sync.Mutex
	events []auditx.Event
	down   bool
}

func (a *audit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.down {
		return errors.New("audit is down")
	}
	a.events = append(a.events, ev)
	return nil
}

type env struct {
	t     *testing.T
	h     *rpc.Handler
	store *store.Postgres
	pool  *pgxpool.Pool
	audit *audit
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool, err := postgres.Open(context.Background(), sdkconfig.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 8})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	objs, err := objects.NewMinio(config.Storage{Endpoint: "minio:9000", PublicEndpoint: "https://cdn.example.com", Bucket: "shop-images", AccessKey: "a", SecretKey: "b"})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, store: store.NewPostgres(pool), pool: pool, audit: &audit{}}
	e.h = rpc.NewHandler(e.store, objs, e.audit, slog.New(slog.DiscardHandler))
	return e
}

func (e *env) count(from string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func as(typ auth.PrincipalType, id string, scopes ...string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: id, Type: typ, Scopes: scopes})
}

func visitor() context.Context { return as(auth.TypeAnonymous, "anonymous", "shop.read") }

func seller(id string) context.Context {
	return as(auth.TypeUser, id, "shop.read", "shop.write")
}

func staff(scopes ...string) context.Context {
	return as(auth.TypeUser, "staff-1", append([]string{"shop.read"}, scopes...)...)
}

func wantCode(t *testing.T, err error, code codes.Code) {
	t.Helper()
	if got := status.Code(err); got != code {
		t.Errorf("code = %v (%v), want %v", got, err, code)
	}
}

func (e *env) open(owner, slug string) *shopv1.Shop {
	e.t.Helper()
	res, err := e.h.CreateShop(seller(owner), &shopv1.CreateShopRequest{Name: "Nhà Sách An Nhiên", Slug: slug, Province: ha, WardCode: ward})
	if err != nil {
		e.t.Fatal(err)
	}
	return res.GetShop()
}

func (e *env) suspend(id string, on bool, reason string) (*shopv1.Shop, error) {
	return e.suspendFor(id, on, shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_OTHER, reason)
}

func (e *env) suspendFor(id string, on bool, code shopv1.ShopSuspensionReason, note string) (*shopv1.Shop, error) {
	res, err := e.h.SetShopSuspension(staff("shop.suspend", "shop.view"), &shopv1.SetShopSuspensionRequest{ShopId: id, Suspended: on, ReasonCode: code, Reason: note})
	return res.GetShop(), err
}
