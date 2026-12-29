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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

type unhideUpstream struct {
	engagementv1.EngagementServiceClient
	unhides, lists atomic.Int64
	err            error
}

func (u *unhideUpstream) UnhideReview(context.Context, *engagementv1.UnhideReviewRequest, ...grpc.CallOption) (*engagementv1.UnhideReviewResponse, error) {
	u.unhides.Add(1)
	return &engagementv1.UnhideReviewResponse{}, u.err
}

func (u *unhideUpstream) ListHiddenReviews(context.Context, *engagementv1.ListHiddenReviewsRequest, ...grpc.CallOption) (*engagementv1.ListHiddenReviewsResponse, error) {
	u.lists.Add(1)
	return &engagementv1.ListHiddenReviewsResponse{Reviews: []*engagementv1.HiddenReview{{Reason: "spam link"}}}, nil
}

func callEngagement(t *testing.T, up engagementv1.EngagementServiceClient, method, scope string) (int, string) {
	t.Helper()
	f := newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Engagement: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/platform.engagement.v1.EngagementService/"+method, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if scope != "" {
		req.Header.Set("Authorization", "Bearer "+f.token(t, scope))
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestUnhideAndListHiddenAreForwarded(t *testing.T) {
	up := &unhideUpstream{}
	if code, body := callEngagement(t, up, "UnhideReview", "review.hide"); code != http.StatusOK || up.unhides.Load() != 1 {
		t.Fatalf("UnhideReview = %d %s, %d calls", code, body, up.unhides.Load())
	}
	if code, body := callEngagement(t, up, "ListHiddenReviews", "review.view"); code != http.StatusOK || !strings.Contains(body, "spam link") {
		t.Fatalf("ListHiddenReviews = %d %s", code, body)
	}
	down := &unhideUpstream{err: status.Error(codes.Unavailable, "down")}
	if code, body := callEngagement(t, down, "UnhideReview", "review.hide"); code != http.StatusServiceUnavailable || down.unhides.Load() != 1 {
		t.Fatalf("UnhideReview while down = %d %s, %d calls; want 503 after 1", code, body, down.unhides.Load())
	}
}

func TestUnhideAndListHiddenAreRefused(t *testing.T) {
	for _, method := range []string{"UnhideReview", "ListHiddenReviews"} {
		up := &unhideUpstream{}
		if code, body := callEngagement(t, up, method, ""); code != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d %s, want 401", method, code, body)
		}
		if code, body := callEngagement(t, up, method, "engagement:write"); code != http.StatusForbidden {
			t.Errorf("buyer %s = %d %s, want 403", method, code, body)
		}
		if n := up.unhides.Load() + up.lists.Load(); n != 0 {
			t.Errorf("%s reached engagement %d times", method, n)
		}
	}
}
