package listingv1_test

import "testing"

func TestBatchUpdateOffersContract(t *testing.T) {
	fd, _ := tcFile(t, listingProto)
	tcShape(t, fd, "BatchUpdateOffersRequest", map[string]string{"idempotency_key": "1 string", "updates": "2 repeated message:platform.listing.v1.OfferUpdate"})
	tcShape(t, fd, "OfferUpdate", map[string]string{
		"listing_id": "1 string", "variant_id": "2 string", "price": "3 message:platform.listing.v1.PriceChange", "stock": "4 message:platform.listing.v1.StockChange",
	})
	tcShape(t, fd, "PriceChange", map[string]string{"price": "1 int64", "expected_price": "2 int64"})
	tcShape(t, fd, "StockChange", map[string]string{"delta": "1 int32", "expected_stock": "2 int32"})
	tcEnum(t, fd, "OfferUpdateStatus", map[string]int{
		"OFFER_UPDATE_STATUS_UNSPECIFIED": 0, "OFFER_UPDATE_STATUS_OK": 1, "OFFER_UPDATE_STATUS_CONFLICT": 2,
		"OFFER_UPDATE_STATUS_STOCK_BELOW_ZERO": 3, "OFFER_UPDATE_STATUS_LOCKED": 4, "OFFER_UPDATE_STATUS_NOT_FOUND": 5,
		"OFFER_UPDATE_STATUS_INVALID": 6, "OFFER_UPDATE_STATUS_NOT_APPLIED": 7,
	})
	tcCheck(t, "BatchUpdateOffers", tcRPCComment(t, fd, "ListingService", "BatchUpdateOffers"), "listing.write", "50", "INVALID_ARGUMENT", "together", "idempotency_key")
}
