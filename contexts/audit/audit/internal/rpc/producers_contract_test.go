package rpc_test

import (
	"maps"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestAuditAcceptsPromotionVoucherEvents(t *testing.T) {
	h, _ := newHandler(t)
	c := dial(t, h, quiet())
	promotion := wire("x-principal-id", "service-promotion", "x-principal-type", "service", "x-principal-scopes", "audit.write")
	percent := promotionv1.DiscountType_DISCOUNT_TYPE_PERCENT.String()
	events := []*auditv1.WriteAuditEventRequest{
		{ActorId: "adm-1", Action: "voucher.platform_create", TargetType: "voucher", TargetId: "PLAT10", Metadata: map[string]string{"discount_type": percent, "value": "10"}},
		{ActorId: "adm-2", Action: "voucher.admin_create", TargetType: "voucher", TargetId: "SHOP10", Metadata: map[string]string{"discount_type": percent, "value": "10", "seller_id": "s-1"}},
		{ActorId: "adm-1", Action: "voucher.update", TargetType: "voucher", TargetId: "SALE10", Metadata: map[string]string{"quota": "20", "ends_at": "2027-01-01T00:00:00Z"}},
		{ActorId: "adm-1", Action: "voucher.deactivate", TargetType: "voucher", TargetId: "OLD10"},
		{ActorId: "adm-1", Action: "voucher.delete", TargetType: "voucher", TargetId: "GONE10", Metadata: map[string]string{"used": "true"}},
	}
	for _, ev := range events {
		if _, err := c.WriteAuditEvent(promotion, ev); err != nil {
			t.Fatalf("WriteAuditEvent %s: %v", ev.GetAction(), err)
		}
	}
	for _, want := range events {
		res, err := c.QueryAuditLog(wireAdmin(), &auditv1.QueryAuditLogRequest{TargetType: "voucher", TargetId: proto.String(want.GetTargetId())})
		if err != nil {
			t.Fatalf("QueryAuditLog %s: %v", want.GetTargetId(), err)
		}
		if len(res.GetEvents()) != 1 || res.GetPage().GetTotal() != 1 {
			t.Fatalf("events of %s = %v, want one", want.GetTargetId(), res)
		}
		got := res.GetEvents()[0]
		if got.GetActorId() != want.GetActorId() || got.GetAction() != want.GetAction() || got.GetTargetType() != "voucher" ||
			got.GetTargetId() != want.GetTargetId() || !maps.Equal(got.GetMetadata(), want.GetMetadata()) {
			t.Errorf("stored event = %v, want %v", got, want)
		}
		if got.GetId() == "" || time.Since(got.GetCreatedAt().AsTime()) > time.Minute {
			t.Errorf("stored event %v has no id or time", got)
		}
	}
}
