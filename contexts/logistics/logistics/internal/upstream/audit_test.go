package upstream

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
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

func TestAParcelMoveReachesAuditAsTheLogisticsService(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	audit := &recordingAudit{reqs: make(chan *auditv1.WriteAuditEventRequest, 1), mds: make(chan metadata.MD, 1)}
	srv := grpc.NewServer()
	auditv1.RegisterAuditServiceServer(srv, audit)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := auditx.Dial(config.Audit{Addr: lis.Addr().String()}, "service-logistics", "audit.write")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ev := auditx.Event{ActorID: "admin-1", Action: auditx.ActionParcelMove, TargetType: auditx.TargetParcel, TargetID: "CC1"}
	if err := NewAuditWriter(conn).WriteAuditEvent(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
	got, md := <-audit.reqs, <-audit.mds
	if got.GetAction() != "parcel.move" || got.GetTargetType() != "parcel" || got.GetTargetId() != "CC1" || got.GetActorId() != "admin-1" {
		t.Fatalf("audit received %v", got)
	}
	if id := md.Get("x-principal-id"); len(id) != 1 || id[0] != "service-logistics" {
		t.Fatalf("principal = %v", id)
	}
}
