package voucher

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestAVoucherIsStoredInUpperCaseAndFoundInAnySpelling(t *testing.T) {
	svc, _, _ := newVoucherSvc(t)
	created, err := svc.CreateVoucher(t.Context(), shopParams(" Sale10 "))
	if err != nil {
		t.Fatal(err)
	}
	if created.Code != "SALE10" {
		t.Fatalf("stored code = %q, want SALE10", created.Code)
	}
	for i, typed := range []string{"SALE10", "sale10", " Sale10 "} {
		got, err := svc.GetVoucher(t.Context(), typed)
		if err != nil || got.ID != created.ID {
			t.Errorf("GetVoucher(%q) = %+v, %v", typed, got, err)
		}
		preview, err := svc.Preview(t.Context(), typed, "buyer", 10000, "seller-A")
		if err != nil || !preview.Valid {
			t.Errorf("Preview(%q) = %+v, %v, want a valid voucher", typed, preview, err)
		}
		hold, err := svc.ValidateAndReserve(t.Context(), []string{"r1", "r2", "r3"}[i], typed, "buyer", 10000, "seller-A")
		if err != nil || !hold.Valid || hold.VoucherID != created.ID {
			t.Errorf("ValidateAndReserve(%q) = %+v, %v, want a hold", typed, hold, err)
		}
	}
}

func TestTheSameCodeInAnotherSpellingIsADuplicate(t *testing.T) {
	svc, _, _ := newVoucherSvc(t)
	if _, err := svc.CreateVoucher(t.Context(), shopParams("SALE10")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVoucher(t.Context(), shopParams("sale10")); !errors.Is(err, store.ErrDuplicateCode) {
		t.Fatalf("err = %v, want store.ErrDuplicateCode", err)
	}
}

func TestABlankCodeIsRefusedAsMissing(t *testing.T) {
	svc, _, _ := newVoucherSvc(t)
	res, err := svc.Preview(t.Context(), "  ", "buyer", 10000, "")
	if err != nil || res.Valid || res.Refusal != promotionv1.VoucherRefusal_VOUCHER_REFUSAL_CODE_REQUIRED {
		t.Fatalf("Preview of a blank code = %+v, %v", res, err)
	}
}

func shopParams(code string) CreateVoucherParams {
	return CreateVoucherParams{
		Code: code, Scope: voucherScopeShop, SellerID: "seller-A", DiscountType: discountTypeFixed, DiscountValue: 500, Quota: 10,
	}
}
