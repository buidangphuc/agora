package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type offersUpstream struct {
	listingv1.ListingServiceClient
	reqs []*listingv1.BatchUpdateOffersRequest
	ids  []string
	err  error
}

func (u *offersUpstream) BatchUpdateOffers(ctx context.Context, in *listingv1.BatchUpdateOffersRequest, _ ...grpc.CallOption) (*listingv1.BatchUpdateOffersResponse, error) {
	u.reqs = append(u.reqs, in)
	md, _ := metadata.FromOutgoingContext(ctx)
	u.ids = md.Get("x-principal-id")
	if u.err != nil {
		return nil, u.err
	}
	return &listingv1.BatchUpdateOffersResponse{Results: []*listingv1.OfferResult{{ListingId: "l1", Stock: 8}}}, nil
}

func TestBatchUpdateOffersIsSentOnce(t *testing.T) {
	for name, c := range map[string]struct {
		upstream error
		code     int
		body     string
	}{
		"answer":      {nil, http.StatusOK, `"stock":8`},
		"unavailable": {status.Error(codes.Unavailable, "down"), http.StatusServiceUnavailable, `"unavailable"`},
	} {
		t.Run(name, func(t *testing.T) {
			up := &offersUpstream{err: c.upstream}
			f := newCockpitFixture(t)
			srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Listing: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
			t.Cleanup(srv.Close)
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/platform.listing.v1.ListingService/BatchUpdateOffers",
				strings.NewReader(`{"idempotencyKey":"k","updates":[{"listingId":"l1","stock":{"delta":3,"expectedStock":5}}]}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+f.token(t, "listing.write"))
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != c.code || !strings.Contains(string(body), c.body) {
				t.Errorf("answer = %d %s, want %d with %s", res.StatusCode, body, c.code, c.body)
			}
			if len(up.reqs) != 1 || up.reqs[0].GetIdempotencyKey() != "k" || up.reqs[0].GetUpdates()[0].GetStock().GetDelta() != 3 {
				t.Errorf("upstream requests = %v, want one with the same content", up.reqs)
			}
			if len(up.ids) != 1 || up.ids[0] == "" {
				t.Errorf("forwarded principal = %v, want the seller", up.ids)
			}
		})
	}
}
