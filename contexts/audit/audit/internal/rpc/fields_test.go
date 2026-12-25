package rpc_test

import (
	"maps"
	"testing"

	"google.golang.org/protobuf/proto"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
)

func TestAuditFieldsSurviveWriteAndQueryUnchanged(t *testing.T) {
	for name, want := range map[string]*auditv1.WriteAuditEventRequest{
		"order with metadata": {
			ActorId: "buyer-3", Action: "order.force_fail", TargetType: "order", TargetId: "o-1",
			Metadata: map[string]string{"fail_step": "payment", "reason": `Lý do "A"`},
		},
		"target id that looks like a type": {ActorId: "adm-1", Action: "listing.moderate", TargetType: "listing", TargetId: "order"},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := newHandler(t)
			if _, err := h.WriteAuditEvent(asService("svc-order"), want); err != nil {
				t.Fatal(err)
			}
			res, err := h.QueryAuditLog(asAdmin(), &auditv1.QueryAuditLogRequest{})
			if err != nil || len(res.GetEvents()) != 1 {
				t.Fatalf("query = %v, %v; want one event", res, err)
			}
			got := res.GetEvents()[0]
			if got.GetId() == "" || got.GetActorId() != want.GetActorId() || got.GetAction() != want.GetAction() ||
				got.GetTargetType() != want.GetTargetType() || got.GetTargetId() != want.GetTargetId() ||
				!maps.Equal(got.GetMetadata(), want.GetMetadata()) {
				t.Errorf("event = %v, want the fields of %v", got, want)
			}
		})
	}
}

func TestQueryReturnsTheStoredCreationTime(t *testing.T) {
	h, repo := newHandler(t)
	seedEvent(t, repo, "e1", "adm-1", "kyc.review", "order", "o-1", hr(10))
	res, err := h.QueryAuditLog(asAdmin(), &auditv1.QueryAuditLogRequest{})
	if err != nil || len(res.GetEvents()) != 1 {
		t.Fatalf("query = %v, %v; want one event", res, err)
	}
	if got := res.GetEvents()[0].GetCreatedAt(); !proto.Equal(got, ts(10)) {
		t.Errorf("created_at = %v, want %v", got, ts(10))
	}
}
