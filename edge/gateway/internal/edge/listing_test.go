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
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const (
	moderateListingPath     = "/platform.listing.v1.ListingService/ModerateListing"
	listModerationQueuePath = "/platform.listing.v1.ListingService/ListModerationQueue"
)

type moderationUpstream struct {
	listingv1.ListingServiceClient
	moderate atomic.Int64
	queue    atomic.Int64
}

func (m *moderationUpstream) ModerateListing(context.Context, *listingv1.ModerateListingRequest, ...grpc.CallOption) (*listingv1.ModerateListingResponse, error) {
	m.moderate.Add(1)
	return &listingv1.ModerateListingResponse{}, nil
}

func (m *moderationUpstream) ListModerationQueue(context.Context, *listingv1.ListModerationQueueRequest, ...grpc.CallOption) (*listingv1.ListModerationQueueResponse, error) {
	m.queue.Add(1)
	return &listingv1.ListModerationQueueResponse{}, nil
}

func callModeration(t *testing.T, up *moderationUpstream, path func(f *cockpitFixture) string, auth func(f *cockpitFixture) string) (int, string) {
	t.Helper()
	f := newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Listing: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+path(f), strings.NewReader(`{"listing_id":"l-1","decision":"MODERATION_DECISION_APPROVE"}`))
	req.Header.Set("Content-Type", "application/json")
	if a := auth(f); a != "" {
		req.Header.Set("Authorization", a)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// Scenario: Edge: Admin token reaches listing.
func TestListingForwarderModerationForwards(t *testing.T) {
	up := &moderationUpstream{}
	staff := func(f *cockpitFixture) string { return "Bearer " + f.token(t, "moderation.view", "moderation.decide") }
	if code, body := callModeration(t, up, func(*cockpitFixture) string { return listModerationQueuePath }, staff); code != http.StatusOK {
		t.Fatalf("admin ListModerationQueue = %d %s, want 200", code, body)
	}
	if code, body := callModeration(t, up, func(*cockpitFixture) string { return moderateListingPath }, staff); code != http.StatusOK {
		t.Fatalf("admin ModerateListing = %d %s, want 200", code, body)
	}
	if up.queue.Load() != 1 || up.moderate.Load() != 1 {
		t.Fatalf("upstream calls queue=%d moderate=%d, want 1 and 1", up.queue.Load(), up.moderate.Load())
	}
}
