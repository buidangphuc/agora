package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
)

// recordingAuditClient records the request that reaches the upstream.
type recordingAuditClient struct {
	auditv1.AuditServiceClient
	gotReq *auditv1.QueryAuditLogRequest
	calls  int
}

func (f *recordingAuditClient) QueryAuditLog(
	_ context.Context, in *auditv1.QueryAuditLogRequest, _ ...grpc.CallOption,
) (*auditv1.QueryAuditLogResponse, error) {
	f.calls++
	f.gotReq = in
	return &auditv1.QueryAuditLogResponse{}, nil
}

// Scenario: Gateway forwards the new fields unchanged.
func TestQueryAuditLogForwardsFilters(t *testing.T) {
	up := &recordingAuditClient{}
	e := edge.NewEdge(nil, nil, time.Second, 0, 1000, 1000)
	f := edge.NewAuditForwarder(up, e)

	after := timestamppb.New(time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC))
	before := timestamppb.New(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	req := connect.NewRequest(&auditv1.QueryAuditLogRequest{
		ActorId:       "adm-1",
		TargetType:    "order",
		TargetId:      proto.String("o-1"),
		Action:        proto.String("x' OR '1'='1"),
		CreatedAfter:  after,
		CreatedBefore: before,
	})
	if _, err := f.QueryAuditLog(context.Background(), req); err != nil {
		t.Fatalf("forward: %v", err)
	}
	if up.calls != 1 {
		t.Fatalf("want exactly one upstream call, got %d", up.calls)
	}
	g := up.gotReq
	if g.GetActorId() != "adm-1" || g.GetTargetType() != "order" {
		t.Errorf("existing filters altered: %v", g)
	}
	if g.GetTargetId() != "o-1" {
		t.Errorf("target_id = %q, want o-1", g.GetTargetId())
	}
	if g.GetAction() != "x' OR '1'='1" {
		t.Errorf("action = %q, want unchanged", g.GetAction())
	}
	if !g.GetCreatedAfter().AsTime().Equal(after.AsTime()) {
		t.Errorf("created_after = %v, want %v", g.GetCreatedAfter().AsTime(), after.AsTime())
	}
	if !g.GetCreatedBefore().AsTime().Equal(before.AsTime()) {
		t.Errorf("created_before = %v, want %v", g.GetCreatedBefore().AsTime(), before.AsTime())
	}
}

type pagedAudit struct {
	auditv1.AuditServiceClient
	cursors []string
}

func (p *pagedAudit) QueryAuditLog(
	_ context.Context, in *auditv1.QueryAuditLogRequest, _ ...grpc.CallOption,
) (*auditv1.QueryAuditLogResponse, error) {
	p.cursors = append(p.cursors, in.GetPage().GetCursor())
	return &auditv1.QueryAuditLogResponse{Page: &commonv1.PageResponse{NextCursor: "40"}}, nil
}

func TestQueryAuditLogPagesForAnAdminAndRefusesABuyer(t *testing.T) {
	f := newCockpitFixture(t)
	up := &pagedAudit{}
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Audit: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	query := func(scope string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/platform.audit.v1.AuditService/QueryAuditLog",
			strings.NewReader(`{"page":{"pageSize":20,"cursor":"20"}}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.token(t, scope))
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(b)
	}

	code, body := query("listing.read")
	if code != http.StatusForbidden || !strings.Contains(body, `"code":"permission_denied"`) {
		t.Fatalf("buyer = %d %s, want 403 permission_denied", code, body)
	}
	if len(up.cursors) != 0 {
		t.Fatalf("a refused query reached the upstream: %v", up.cursors)
	}

	code, body = query("audit.view")
	if code != http.StatusOK || !strings.Contains(body, `"nextCursor":"40"`) {
		t.Fatalf("admin = %d %s, want 200 with the next cursor", code, body)
	}
	if len(up.cursors) != 1 || up.cursors[0] != "20" {
		t.Fatalf("upstream cursors = %v, want [20]", up.cursors)
	}
}
