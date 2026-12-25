package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/search/v1/searchv1connect"
)

type countingStock struct {
	searchv1.SearchServiceClient
	calls atomic.Int64
}

func (c *countingStock) GetListingStock(context.Context, *searchv1.GetListingStockRequest, ...grpc.CallOption) (*searchv1.GetListingStockResponse, error) {
	c.calls.Add(1)
	return &searchv1.GetListingStockResponse{}, nil
}

func TestGetListingStockIsNotRoutedAtTheEdge(t *testing.T) {
	f := newCockpitFixture(t)
	search := &countingStock{}
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Search: search}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	for name, bearer := range map[string]string{
		"anonymous": "", "user": "Bearer " + f.token(t, "search:read"), "admin": "Bearer " + f.token(t, "admin", "search:read"),
	} {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, srv.URL+searchv1connect.SearchServiceGetListingStockProcedure, strings.NewReader(`{"listingIds":["l-1"]}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			if bearer != "" {
				req.Header.Set("Authorization", bearer)
			}
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != http.StatusNotImplemented || !strings.Contains(string(body), `"unimplemented"`) {
				t.Errorf("GetListingStock = %d %s, want 501 unimplemented", res.StatusCode, body)
			}
		})
	}
	if n := search.calls.Load(); n != 0 {
		t.Errorf("search received %d calls, want 0", n)
	}
}
