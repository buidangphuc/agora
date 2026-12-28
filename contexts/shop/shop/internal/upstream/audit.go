package upstream

import (
	"context"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
)

type auditWriter struct {
	svc auditv1.AuditServiceClient
}

func NewAuditWriter(conn *grpc.ClientConn) auditx.Writer {
	return &auditWriter{svc: auditv1.NewAuditServiceClient(conn)}
}

func (w *auditWriter) WriteAuditEvent(ctx context.Context, ev auditx.Event) error {
	_, err := w.svc.WriteAuditEvent(ctx, &auditv1.WriteAuditEventRequest{
		ActorId:    ev.ActorID,
		Action:     ev.Action,
		TargetType: ev.TargetType,
		TargetId:   ev.TargetID,
		Metadata:   ev.Metadata,
	})
	return err
}
