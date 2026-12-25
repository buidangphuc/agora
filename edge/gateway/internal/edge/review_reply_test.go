package edge_test

import (
	"context"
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
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

type replyUpstream struct {
	engagementv1.EngagementServiceClient
	principals []string
	err        error
}

func (r *replyUpstream) ReplyToReview(ctx context.Context, req *engagementv1.ReplyToReviewRequest, _ ...grpc.CallOption) (*engagementv1.ReplyToReviewResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	r.principals = append(r.principals, strings.Join(md.Get("x-principal-id"), ","))
	return &engagementv1.ReplyToReviewResponse{Reply: &engagementv1.ReviewReply{Body: req.GetBody()}}, r.err
}

func TestReplyIsForwardedOnceAsTheCaller(t *testing.T) {
	up := &replyUpstream{}
	code, body := callEngagement(t, up, "ReplyToReview", "engagement:write")
	if code != http.StatusOK || len(up.principals) != 1 || up.principals[0] == "" || up.principals[0] == "anonymous" {
		t.Fatalf("ReplyToReview = %d %s, principals %v; want one call as the caller", code, body, up.principals)
	}
	down := &replyUpstream{err: status.Error(codes.Unavailable, "down")}
	if code, body := callEngagement(t, down, "ReplyToReview", "engagement:write"); code != http.StatusServiceUnavailable || len(down.principals) != 1 {
		t.Fatalf("ReplyToReview while down = %d %s after %d calls; want 503 after 1", code, body, len(down.principals))
	}
}

func TestReplyWithABadTokenIsRefused(t *testing.T) {
	up := &replyUpstream{}
	f := newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Engagement: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/platform.engagement.v1.EngagementService/ReplyToReview", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer not-a-token")
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || len(up.principals) != 0 {
		t.Fatalf("status %d after %d upstream calls, want 401 after none", res.StatusCode, len(up.principals))
	}
}
