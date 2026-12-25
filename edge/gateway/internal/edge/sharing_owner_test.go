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
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

type shareUpstream struct {
	sharingv1.SharingServiceClient
	err   error
	calls []string
}

func (s *shareUpstream) note(ctx context.Context, call string) {
	md, _ := metadata.FromOutgoingContext(ctx)
	s.calls = append(s.calls, call+" by "+strings.Join(md.Get("x-principal-id"), ","))
}

func (s *shareUpstream) ListMyShareLinks(ctx context.Context, in *sharingv1.ListMyShareLinksRequest, _ ...grpc.CallOption) (*sharingv1.ListMyShareLinksResponse, error) {
	s.note(ctx, "list "+in.GetPage().GetCursor())
	return &sharingv1.ListMyShareLinksResponse{Links: []*sharingv1.MyShareLink{{ShortCode: "Ab3dE9x"}}}, s.err
}

func (s *shareUpstream) DeleteShareLink(ctx context.Context, in *sharingv1.DeleteShareLinkRequest, _ ...grpc.CallOption) (*sharingv1.DeleteShareLinkResponse, error) {
	s.note(ctx, "delete "+in.GetShortCode())
	return &sharingv1.DeleteShareLinkResponse{}, s.err
}

func callSharing(t *testing.T, up *shareUpstream, method, body string) (int, string) {
	t.Helper()
	f := newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Sharing: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/platform.sharing.v1.SharingService/"+method, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.token(t, "listing.read"))
	req.Header.Set("X-Principal-Id", "somebody-else")
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestShareLinkOwnerCallsCarryTheVerifiedPrincipal(t *testing.T) {
	up := &shareUpstream{}
	if code, body := callSharing(t, up, "ListMyShareLinks", `{"page":{"cursor":"20"}}`); code != http.StatusOK || !strings.Contains(body, "Ab3dE9x") {
		t.Fatalf("ListMyShareLinks = %d %s, want 200 with the link", code, body)
	}
	if code, body := callSharing(t, up, "DeleteShareLink", `{"shortCode":"Ab3dE9x"}`); code != http.StatusOK {
		t.Fatalf("DeleteShareLink = %d %s, want 200", code, body)
	}
	if got := strings.Join(up.calls, "; "); got != "list 20 by user-1; delete Ab3dE9x by user-1" {
		t.Errorf("referral received %s", got)
	}
}

func TestAFailedShareLinkDeleteIsNotRetried(t *testing.T) {
	up := &shareUpstream{err: unavailable()}
	if code, body := callSharing(t, up, "DeleteShareLink", `{"shortCode":"Ab3dE9x"}`); code != http.StatusServiceUnavailable {
		t.Fatalf("DeleteShareLink = %d %s, want 503", code, body)
	}
	if len(up.calls) != 1 {
		t.Errorf("referral received %v, want one call", up.calls)
	}
}
