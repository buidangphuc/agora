package listingv1_test

import "testing"

func TestReturnStockHasFixedNames(t *testing.T) {
	fd, _ := tcFile(t, listingProto)
	rpc := fd.Services().ByName("ListingService").Methods().ByName("ReturnStock")
	if rpc == nil {
		t.Fatal("ListingService has no ReturnStock")
	}
	if rpc.Input().Name() != "ReturnStockRequest" || rpc.Output().Name() != "ReturnStockResponse" {
		t.Errorf("ReturnStock is %s -> %s", rpc.Input().Name(), rpc.Output().Name())
	}
	tcShape(t, fd, "ReturnedUnits", map[string]string{"reservation_id": "1 string", "quantity": "2 int32"})
	tcShape(t, fd, "ReturnStockRequest", map[string]string{
		"return_key": "1 string",
		"items":      "2 repeated message:platform.listing.v1.ReturnedUnits",
	})
	tcShape(t, fd, "ReturnStockResponse", map[string]string{})
	tcShape(t, fd, "ReservationState", map[string]string{
		"reservation_id":    "1 string",
		"status":            "2 enum:platform.listing.v1.ReservationStatus",
		"quantity":          "3 int32",
		"returned_quantity": "4 int32",
	})
	tcCheck(t, "ReturnStock", tcRPCComment(t, fd, "ListingService", "ReturnStock"), "once per return_key", "all items or none",
		"INVALID_ARGUMENT", "NOT_FOUND", "FAILED_PRECONDITION", "Service only", "listing.write", "not routed at the edge")
}
