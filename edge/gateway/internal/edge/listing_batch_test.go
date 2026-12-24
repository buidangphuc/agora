package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type batchListingUpstream struct {
	listingv1.ListingServiceClient
	ids    []string
	scopes []string
	calls  int
}

func (u *batchListingUpstream) BatchGetListings(ctx context.Context, in *listingv1.BatchGetListingsRequest, _ ...grpc.CallOption) (*listingv1.BatchGetListingsResponse, error) {
	u.calls++
	u.ids = in.GetIds()
	md, _ := metadata.FromOutgoingContext(ctx)
	u.scopes = md.Get("x-principal-scopes")
	return &listingv1.BatchGetListingsResponse{Listings: []*listingv1.Listing{{Id: "b", Title: "Lamp"}}}, nil
}

func TestBatchGetListingsIsForwardedForGuests(t *testing.T) {
	up := &batchListingUpstream{}
	f := newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Listing: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)

	res, err := srv.Client().Post(srv.URL+"/platform.listing.v1.ListingService/BatchGetListings", "application/json",
		strings.NewReader(`{"ids":["b","a","b"]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"title":"Lamp"`) {
		t.Fatalf("guest batch read = %d %s, want 200 with the listing", res.StatusCode, body)
	}
	if up.calls != 1 || !slices.Equal(up.ids, []string{"b", "a", "b"}) {
		t.Errorf("upstream calls = %d ids = %v, want one call with the ids unchanged", up.calls, up.ids)
	}
	if len(up.scopes) != 1 || !strings.Contains(up.scopes[0], "listing.read") {
		t.Errorf("forwarded scopes = %v, want the public scopes", up.scopes)
	}
}
