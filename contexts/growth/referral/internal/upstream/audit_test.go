package upstream

import (
	"context"
	"maps"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/config"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
)

type recordingAudit struct {
	auditv1.UnimplementedAuditServiceServer
	reqs chan *auditv1.WriteAuditEventRequest
	mds  chan metadata.MD
}

func (r *recordingAudit) WriteAuditEvent(ctx context.Context, req *auditv1.WriteAuditEventRequest) (*auditv1.WriteAuditEventResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	r.reqs <- req
	r.mds <- md
	return &auditv1.WriteAuditEventResponse{}, nil
}

func TestARewardDecisionReachesAuditAsTheReferralService(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	audit := &recordingAudit{reqs: make(chan *auditv1.WriteAuditEventRequest, 1), mds: make(chan metadata.MD, 1)}
	srv := grpc.NewServer()
	auditv1.RegisterAuditServiceServer(srv, audit)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := auditx.Dial(config.Audit{Addr: lis.Addr().String()}, "service-referral", "audit.write")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ev := auditx.Event{
		ActorID: "admin-1", Action: auditx.ActionReferralRewardResolve, TargetType: auditx.TargetReferralReward, TargetID: "rwd_1",
		Metadata: map[string]string{"resolution": "void", "note": "tự mua"},
	}
	if err := NewAuditWriter(conn).WriteAuditEvent(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
	got, md := <-audit.reqs, <-audit.mds
	if got.GetActorId() != ev.ActorID || got.GetAction() != ev.Action || got.GetTargetType() != ev.TargetType || got.GetTargetId() != ev.TargetID ||
		!maps.Equal(got.GetMetadata(), ev.Metadata) {
		t.Fatalf("audit received %v, want %+v", got, ev)
	}
	if id, kind := md.Get("x-principal-id"), md.Get("x-principal-type"); len(id) != 1 || id[0] != "service-referral" || len(kind) != 1 || kind[0] != "service" {
		t.Fatalf("principal = %v %v, want the referral service", id, kind)
	}
}
