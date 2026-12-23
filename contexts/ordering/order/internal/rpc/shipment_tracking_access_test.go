package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func trackingRig(t *testing.T) (orderRig, store.Shipment) {
	t.Helper()
	r := newOrderRig(t, &fakeAudit{})
	sh, err := r.ships.CreateShipment(context.Background(), store.Shipment{
		OrderID: "ord_p", Carrier: "SPX", TrackingCode: "SPX-TRACK-1",
		Checkpoints: []store.ShipmentCheckpoint{{Location: "Hub A", Description: "picked up"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ships.AddShipmentCheckpoint(context.Background(), store.ShipmentCheckpoint{
		ShipmentID: sh.ID, Location: "Hub B", Description: "in transit",
	}); err != nil {
		t.Fatal(err)
	}
	return r, sh
}

func TestGetShipmentTrackingBuyerAndSellerAllowed(t *testing.T) {
	r, _ := trackingRig(t)
	buyer := scopedUser("buyer_1", "order.read")
	resp, err := r.h.GetShipmentTracking(buyer, &orderv1.GetShipmentTrackingRequest{OrderId: "ord_p"})
	if err != nil {
		t.Fatalf("buyer by order_id: %v", err)
	}
	if got := len(resp.GetShipment().GetCheckpoints()); got != 2 {
		t.Fatalf("buyer checkpoints = %d, want 2", got)
	}
	seller := scopedUser("sa", "order.read")
	resp, err = r.h.GetShipmentTracking(seller, &orderv1.GetShipmentTrackingRequest{TrackingCode: "SPX-TRACK-1"})
	if err != nil {
		t.Fatalf("seller by tracking_code: %v", err)
	}
	if got := len(resp.GetShipment().GetCheckpoints()); got != 2 {
		t.Fatalf("seller checkpoints = %d, want 2", got)
	}
}

func TestGetShipmentTrackingServiceAndAdminAllowed(t *testing.T) {
	r, sh := trackingRig(t)
	req := &orderv1.GetShipmentTrackingRequest{ShipmentId: sh.ID}
	if _, err := r.h.GetShipmentTracking(serviceCtx("order.read"), req); err != nil {
		t.Fatalf("service with order.read: %v", err)
	}
	if _, err := r.h.GetShipmentTracking(adminUser(), req); err != nil {
		t.Fatalf("admin: %v", err)
	}
}

func TestGetShipmentTrackingStrangerPermissionDenied(t *testing.T) {
	r, sh := trackingRig(t)
	stranger := scopedUser("stranger_1", "order.read", "order.write")
	for _, req := range []*orderv1.GetShipmentTrackingRequest{
		{OrderId: "ord_p"},
		{ShipmentId: sh.ID},
		{TrackingCode: "SPX-TRACK-1"},
	} {
		resp, err := r.h.GetShipmentTracking(stranger, req)
		wantCode(t, err, codes.PermissionDenied)
		if resp != nil {
			t.Fatalf("response must be nil for a stranger, got %v", resp)
		}
	}
}

func TestGetShipmentTrackingServiceWithoutScopeDenied(t *testing.T) {
	r, _ := trackingRig(t)
	_, err := r.h.GetShipmentTracking(serviceCtx("order.write"), &orderv1.GetShipmentTrackingRequest{TrackingCode: "SPX-TRACK-1"})
	wantCode(t, err, codes.PermissionDenied)
}

func TestGetShipmentTrackingAnonymousUnauthenticated(t *testing.T) {
	r, _ := trackingRig(t)
	req := &orderv1.GetShipmentTrackingRequest{TrackingCode: "SPX-TRACK-1"}
	_, err := r.h.GetShipmentTracking(context.Background(), req)
	wantCode(t, err, codes.Unauthenticated)
	anon := withPrincipal(context.Background(), &commonv1.Principal{Id: "anonymous", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS})
	_, err = r.h.GetShipmentTracking(anon, req)
	wantCode(t, err, codes.Unauthenticated)
}

func TestGetShipmentTrackingInvalidAndUnknown(t *testing.T) {
	r, _ := trackingRig(t)
	user := scopedUser("buyer_1", "order.read")
	_, err := r.h.GetShipmentTracking(user, &orderv1.GetShipmentTrackingRequest{})
	wantCode(t, err, codes.InvalidArgument)
	_, err = r.h.GetShipmentTracking(user, &orderv1.GetShipmentTrackingRequest{TrackingCode: "NOPE"})
	wantCode(t, err, codes.NotFound)
}
