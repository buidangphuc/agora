package promotionv1_test

import (
	"reflect"
	"testing"
)

func TestTheBuyerLimitFieldsAreFixed(t *testing.T) {
	f := loadFile(t)
	for name, want := range map[string]map[string]string{
		"FlashSaleCampaign":            {"per_buyer_limit": "12 TYPE_INT64"},
		"CreateCampaignRequest":        {"per_buyer_limit": "8 TYPE_INT64"},
		"UpdateCampaignRequest":        {"per_buyer_limit": "6 TYPE_INT64"},
		"GetActiveFlashSaleResponse":   {"buyer_remaining": "3 TYPE_INT64"},
		"ReserveFlashSaleStockRequest": {"buyer_id": "7 TYPE_STRING"},
	} {
		m, _, ok := f.message(name)
		if !ok {
			t.Fatalf("message %s missing", name)
		}
		got := fields(m)
		for field, w := range want {
			if got[field] != w {
				t.Errorf("%s.%s = %q, want %q", name, field, got[field], w)
			}
		}
	}
	m, _, _ := f.message("GetActiveFlashSaleRequest")
	if got := fields(m); !reflect.DeepEqual(got, map[string]string{"listing_id": "1 TYPE_STRING"}) {
		t.Errorf("GetActiveFlashSaleRequest = %v, want only listing_id: the buyer is the principal", got)
	}
	for _, m := range gcLoad(t).MessageType {
		if m.Name != "GetActiveFlashSaleResponse" {
			continue
		}
		for _, field := range m.Field {
			if field.Name == "buyer_remaining" && !field.Proto3Optional {
				t.Error("buyer_remaining has no presence: a visitor could not be told from a buyer with nothing left")
			}
		}
	}
}
