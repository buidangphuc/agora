package analyticsv1_test

import "testing"

func TestStockReportShape(t *testing.T) {
	fd, _ := dsFile(t, dsAnalyticsProto)
	rpc := dsMethod(t, fd, "GetStockReport")
	if in, out := rpc.Input().Name(), rpc.Output().Name(); in != "GetStockReportRequest" || out != "GetStockReportResponse" {
		t.Errorf("GetStockReport takes %s and answers %s", in, out)
	}
	dsShape(t, fd, "GetStockReportRequest", map[string]string{"seller_id": "1 string", "limit": "2 int32"})
	dsShape(t, fd, "StockRow", map[string]string{
		"listing_id": "1 string", "variant_id": "2 string", "stock": "3 int32",
		"out_of_stock_since": "4 message:google.protobuf.Timestamp",
		"out_of_stock_time":  "5 message:google.protobuf.Duration",
		"known_since":        "6 message:google.protobuf.Timestamp",
	})
	dsShape(t, fd, "GetStockReportResponse", map[string]string{
		"rows": "1 repeated message:platform.analytics.v1.StockRow", "unit_count": "2 int32", "out_of_stock_count": "3 int32",
	})
	dsCheck(t, "GetStockReportRequest.limit", dsFieldComment(t, fd, "GetStockReportRequest", "limit"), "1 to 100", "INVALID_ARGUMENT")
}
