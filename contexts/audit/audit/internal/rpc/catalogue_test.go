package rpc_test

import (
	"encoding/json"
	"os"
	"testing"

	"google.golang.org/grpc/codes"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
)

func TestWriteAuditEventRefusesANameOutsideTheCatalogue(t *testing.T) {
	h, _ := newHandler(t)
	for name, req := range map[string]*auditv1.WriteAuditEventRequest{
		"action":      {Action: "review.hidden", TargetType: "review", TargetId: "r-1"},
		"target type": {Action: "review.hide", TargetType: "Review", TargetId: "r-1"},
		"no target":   {Action: "review.hide", TargetId: "r-1"},
	} {
		if _, err := h.WriteAuditEvent(asService("svc-order"), req); code(err) != codes.InvalidArgument {
			t.Errorf("%s: err = %v, want InvalidArgument", name, err)
		}
	}
	mustQuery(t, h, &auditv1.QueryAuditLogRequest{}, nil, 0)
}

func TestWriteAuditEventAcceptsEveryNameOfTheCatalogue(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/audit-catalogue.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared struct {
		Actions     []string `json:"actions"`
		TargetTypes []string `json:"target_types"`
	}
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	h, _ := newHandler(t)
	write := func(action, targetType string) {
		if _, err := h.WriteAuditEvent(asService("svc-order"), &auditv1.WriteAuditEventRequest{Action: action, TargetType: targetType}); err != nil {
			t.Errorf("%s on %s: %v", action, targetType, err)
		}
	}
	for _, action := range shared.Actions {
		write(action, shared.TargetTypes[0])
	}
	for _, targetType := range shared.TargetTypes {
		write(shared.Actions[0], targetType)
	}
}
