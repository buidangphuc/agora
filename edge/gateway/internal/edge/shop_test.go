package edge_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

var shopStaffProcedures = map[string]string{
	"platform.shop.v1.ShopService/ListShopsForStaff": "shop.view",
	"platform.shop.v1.ShopService/SetShopSuspension": "shop.suspend",
}

func TestShopStaffProceduresAreGated(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	for method, permission := range shopStaffProcedures {
		requireRefused(t, call, method, "visitor", nil, http.StatusUnauthorized)
		requireRefused(t, call, method, "voucher member", []string{"listing.read", "shop.read", "voucher.view", "voucher.edit"}, http.StatusForbidden)
		requireRefused(t, call, method, "old admin scopes", []string{"admin", "shop.write"}, http.StatusForbidden)
		requireForwarded(t, call, method, "member with "+permission, []string{permission})
	}
}

type fakeShops struct {
	shopv1.UnimplementedShopServiceServer
	mu     sync.Mutex
	scopes map[string][]string
}

func (f *fakeShops) see(ctx context.Context, rpc, need string) error {
	md, _ := metadata.FromIncomingContext(ctx)
	var scopes []string
	if v := md.Get("x-principal-scopes"); len(v) > 0 {
		scopes = strings.Split(v[0], ",")
	}
	f.mu.Lock()
	f.scopes[rpc] = scopes
	f.mu.Unlock()
	if !slices.Contains(scopes, need) {
		return status.Error(codes.PermissionDenied, "missing scope")
	}
	return nil
}

func (f *fakeShops) GetShop(ctx context.Context, _ *shopv1.GetShopRequest) (*shopv1.GetShopResponse, error) {
	return &shopv1.GetShopResponse{}, f.see(ctx, "GetShop", "shop.read")
}

func (f *fakeShops) BatchGetShops(ctx context.Context, _ *shopv1.BatchGetShopsRequest) (*shopv1.BatchGetShopsResponse, error) {
	return &shopv1.BatchGetShopsResponse{}, f.see(ctx, "BatchGetShops", "shop.read")
}

func (f *fakeShops) CreateShop(ctx context.Context, _ *shopv1.CreateShopRequest) (*shopv1.CreateShopResponse, error) {
	return &shopv1.CreateShopResponse{}, f.see(ctx, "CreateShop", "shop.write")
}

func TestAVisitorReadsShops(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	shops := &fakeShops{scopes: map[string][]string{}}
	srv := grpc.NewServer()
	shopv1.RegisterShopServiceServer(srv, shops)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	clients, err := upstream.Dial(time.Second, []upstream.Addr{{Name: "shop", Address: lis.Addr().String()}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clients.Close)
	_, verifier := jwksVerifier(t)
	e := edge.NewEdge(verifier, []string{"listing.read", "search:read", "shop.read"}, 30*time.Second, 0, 100000, 100000)
	web := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(web.Close)

	for rpc, want := range map[string]int{"GetShop": http.StatusOK, "BatchGetShops": http.StatusOK, "CreateShop": http.StatusForbidden} {
		res, err := web.Client().Post(web.URL+"/platform.shop.v1.ShopService/"+rpc, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s by a visitor = %d, want %d", rpc, res.StatusCode, want)
		}
		shops.mu.Lock()
		if !slices.Contains(shops.scopes[rpc], "shop.read") {
			t.Errorf("%s reached shop with %v, want shop.read", rpc, shops.scopes[rpc])
		}
		shops.mu.Unlock()
	}
}

func TestImportShopIsNotRouted(t *testing.T) {
	call := edgeWithCountingUpstream(t)
	requireRefused(t, call, "platform.shop.v1.ShopService/ImportShop", "every scope", []string{"admin", "shop.write", "shop.import", "shop.view", "shop.suspend"}, http.StatusNotImplemented)
}
