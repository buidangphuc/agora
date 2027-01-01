package analyticsv1_test

import (
	"maps"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestStockReportShape(t *testing.T) {
	fd, _ := dsFile(t, dsAnalyticsProto)
	rpc := dsMethod(t, fd, "GetStockReport")
	if in, out := rpc.Input().Name(), rpc.Output().Name(); in != "GetStockReportRequest" || out != "GetStockReportResponse" {
		t.Errorf("GetStockReport takes %s and answers %s", in, out)
	}
	dsShape(t, fd, "GetStockReportRequest", map[string]string{"seller_id": "1 string", "limit": "2 int32", "view": "3 enum:platform.analytics.v1.StockReportView"})
	dsShape(t, fd, "StockRow", map[string]string{
		"listing_id": "1 string", "variant_id": "2 string", "stock": "3 int32",
		"out_of_stock_since": "4 message:google.protobuf.Timestamp",
		"out_of_stock_time":  "5 message:google.protobuf.Duration",
		"known_since":        "6 message:google.protobuf.Timestamp",
		"units_30d":          "7 int64", "revenue_30d": "8 int64", "days_of_cover": "9 optional double",
		"abc_class": "10 enum:platform.analytics.v1.AbcClass", "unsold_30d": "11 bool",
	})
	dsShape(t, fd, "GetStockReportResponse", map[string]string{
		"rows": "1 repeated message:platform.analytics.v1.StockRow", "unit_count": "2 int32", "out_of_stock_count": "3 int32", "unsold_count": "4 int32",
	})
	dsCheck(t, "GetStockReportRequest.limit", dsFieldComment(t, fd, "GetStockReportRequest", "limit"), "1 to 100", "INVALID_ARGUMENT")
}

func TestStockReportEnums(t *testing.T) {
	fd, _ := dsFile(t, dsAnalyticsProto)
	for name, want := range map[string]map[string]int{
		"StockReportView": {"STOCK_REPORT_VIEW_UNSPECIFIED": 0, "STOCK_REPORT_VIEW_URGENT": 1, "STOCK_REPORT_VIEW_UNSOLD": 2},
		"AbcClass":        {"ABC_CLASS_UNSPECIFIED": 0, "ABC_CLASS_A": 1, "ABC_CLASS_B": 2, "ABC_CLASS_C": 3},
	} {
		got := map[string]int{}
		values := fd.Enums().ByName(protoreflect.Name(name)).Values()
		for i := range values.Len() {
			got[string(values.Get(i).Name())] = int(values.Get(i).Number())
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}
