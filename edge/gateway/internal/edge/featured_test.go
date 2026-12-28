package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
)

type fakeFeatured struct {
	listingv1.UnimplementedListingServiceServer
	mu   sync.Mutex
	sets int
}

func (f *fakeFeatured) ListFeaturedListings(context.Context, *listingv1.ListFeaturedListingsRequest) (*listingv1.ListFeaturedListingsResponse, error) {
	return &listingv1.ListFeaturedListingsResponse{ListingIds: []string{"l-1"}}, nil
}

func (f *fakeFeatured) SetFeaturedListings(ctx context.Context, _ *listingv1.SetFeaturedListingsRequest) (*listingv1.SetFeaturedListingsResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get("x-principal-type"); len(v) == 0 || v[0] == "anonymous" {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	f.mu.Lock()
	f.sets++
	f.mu.Unlock()
	return nil, status.Error(codes.Unavailable, "down")
}

func TestFeaturedProductsAtTheEdge(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listings := &fakeFeatured{}
	srv := grpc.NewServer()
	listingv1.RegisterListingServiceServer(srv, listings)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	clients, err := upstream.Dial(time.Second, []upstream.Addr{{Name: "listing", Address: lis.Addr().String()}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clients.Close)
	key, verifier := jwksVerifier(t)
	fixture := &cockpitFixture{key: key}
	e := edge.NewEdge(verifier, []string{"listing.read", "search:read"}, 30*time.Second, 0, 100000, 100000)
	web := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(web.Close)

	call := func(rpc, token string) (int, string) {
		req, err := http.NewRequest(http.MethodPost, web.URL+"/platform.listing.v1.ListingService/"+rpc, strings.NewReader(`{"shopId":"s-1"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := web.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}

	if code, body := call("ListFeaturedListings", ""); code != http.StatusOK || !strings.Contains(body, "l-1") {
		t.Errorf("ListFeaturedListings by a visitor = %d %s, want 200 with the ids", code, body)
	}
	if code, _ := call("SetFeaturedListings", ""); code != http.StatusUnauthorized {
		t.Errorf("SetFeaturedListings by a visitor = %d, want 401", code)
	}
	if code, _ := call("SetFeaturedListings", fixture.token(t, "listing.read", "listing.write")); code != http.StatusServiceUnavailable {
		t.Errorf("SetFeaturedListings while listing is down = %d, want 503", code)
	}
	listings.mu.Lock()
	defer listings.mu.Unlock()
	if listings.sets != 1 {
		t.Errorf("the change reached listing %d times, want once", listings.sets)
	}
}
