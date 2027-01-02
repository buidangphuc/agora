package rpc_test

import (
	"maps"
	"testing"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestNoAnswerShowsTheReporterKeptForErasure(t *testing.T) {
	h, _ := newHandler(t)
	if _, err := h.WriteAuditEvent(asService("service-engagement"), &auditv1.WriteAuditEventRequest{
		Action: "report.resolve", TargetType: "report", TargetId: "rp-1",
		Metadata: map[string]string{"about_user_ids": "seller-1", "erasure_reporter_id": "buyer-1", "resolution_note": "n"},
	}); err != nil {
		t.Fatal(err)
	}
	staff := principalCtx(auth.Principal{ID: "u-1", Type: auth.TypeUser, Scopes: []string{staffperm.AuditView}})
	want := map[string]string{"about_user_ids": "seller-1", "resolution_note": "n"}
	for range 2 {
		res, err := h.QueryAuditLog(staff, &auditv1.QueryAuditLogRequest{})
		if err != nil || len(res.GetEvents()) != 1 || !maps.Equal(res.GetEvents()[0].GetMetadata(), want) {
			t.Fatalf("events = %v, %v, want metadata %v", res.GetEvents(), err, want)
		}
	}
}
