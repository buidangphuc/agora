package rpc_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestGetActiveFlashSaleAnswersCampaignFields(t *testing.T) {
	r := startRig(t, rigOpts{})
	now := time.Now().Truncate(time.Microsecond)
	seeded, err := r.campaigns.Create(t.Context(), store.FlashSaleCampaign{
		ListingID: "l1", VariantID: "v1", SalePrice: 499000, StockCap: 10, StockSold: 3, SellerID: "seller-1",
		StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
	}, campaignRow)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := r.fc.GetActiveFlashSale(anonCtx(t), &promotionv1.GetActiveFlashSaleRequest{ListingId: "l1"})
	if err != nil {
		t.Fatal(err)
	}
	c := resp.GetCampaign()
	if !resp.GetActive() || c.GetId() != seeded.ID || c.GetListingId() != "l1" || c.GetVariantId() != "v1" {
		t.Fatalf("answer = %v, want the live campaign %s of l1/v1", resp, seeded.ID)
	}
	if c.GetSalePrice() != 499000 || c.GetStockCap() != 10 || c.GetStockSold() != 3 {
		t.Errorf("sale price %d, cap %d, sold %d; want 499000, 10, 3", c.GetSalePrice(), c.GetStockCap(), c.GetStockSold())
	}
	if !c.GetStartsAt().AsTime().Equal(seeded.StartsAt) || !c.GetEndsAt().AsTime().Equal(seeded.EndsAt) {
		t.Errorf("window = %v to %v, want %v to %v", c.GetStartsAt().AsTime(), c.GetEndsAt().AsTime(), seeded.StartsAt, seeded.EndsAt)
	}

	stock, err := r.fc.GetFlashSaleStock(anonCtx(t), &promotionv1.GetFlashSaleStockRequest{CampaignId: c.GetId()})
	if err != nil {
		t.Fatal(err)
	}
	if stock.GetRemaining() != 7 {
		t.Errorf("remaining = %d, want 7", stock.GetRemaining())
	}
}

func TestCreateThenListMyCampaignKeepsPriceAndCap(t *testing.T) {
	c := newCampaignRig(t)
	starts := time.Now().Add(time.Hour).Truncate(time.Microsecond)
	created, err := c.fc.CreateCampaign(sellerCtx(t), &promotionv1.CreateCampaignRequest{
		ListingId: "l1", SalePrice: 50000, StockCap: 10, IdempotencyKey: testIdem,
		StartsAt: timestamppb.New(starts), EndsAt: timestamppb.New(starts.Add(time.Hour)),
	})
	if err != nil {
		t.Fatal(err)
	}

	resp, err := c.fc.ListMyCampaigns(sellerCtx(t), &promotionv1.ListMyCampaignsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetCampaigns()) != 1 {
		t.Fatalf("campaigns = %v, want the created one", resp.GetCampaigns())
	}
	got := resp.GetCampaigns()[0]
	if got.GetId() != created.GetCampaign().GetId() || got.GetListingId() != "l1" || got.GetSellerId() != "seller-1" {
		t.Errorf("campaign = %v, want %s of seller-1 on l1", got, created.GetCampaign().GetId())
	}
	if got.GetSalePrice() != 50000 || got.GetStockCap() != 10 || got.GetStockSold() != 0 {
		t.Errorf("sale price %d, cap %d, sold %d; want 50000, 10, 0", got.GetSalePrice(), got.GetStockCap(), got.GetStockSold())
	}
	if got.GetStatus() != promotionv1.CampaignStatus_CAMPAIGN_STATUS_SCHEDULED || !got.GetStartsAt().AsTime().Equal(starts) || !got.GetEndsAt().AsTime().Equal(starts.Add(time.Hour)) {
		t.Errorf("status %v from %v to %v, want SCHEDULED for the typed window", got.GetStatus(), got.GetStartsAt().AsTime(), got.GetEndsAt().AsTime())
	}
}

func TestListVouchersReturnsPlatformVoucherFields(t *testing.T) {
	r := startRig(t, rigOpts{})
	starts := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	ends := starts.Add(48 * time.Hour)
	created, err := r.vc.CreateVoucher(adminCtx(t), &promotionv1.CreateVoucherRequest{
		Code: "SUMMER15", Scope: promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM,
		DiscountType: promotionv1.DiscountType_DISCOUNT_TYPE_PERCENT, DiscountValue: 15,
		MinSpend: 200000, MaxDiscount: 50000, Quota: 100,
		StartsAt: timestamppb.New(starts), EndsAt: timestamppb.New(ends),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.vouchers.IncrementUsed(t.Context(), created.GetVoucher().GetId(), 4); err != nil {
		t.Fatal(err)
	}

	resp, err := r.vc.ListVouchers(anonCtx(t), &promotionv1.ListVouchersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetVouchers()) != 1 {
		t.Fatalf("vouchers = %v, want [SUMMER15]", codesOfProto(resp.GetVouchers()))
	}
	v := resp.GetVouchers()[0]
	if v.GetId() != created.GetVoucher().GetId() || v.GetCode() != "SUMMER15" || v.GetScope() != promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM || !v.GetActive() {
		t.Errorf("voucher = %v, want the active platform voucher SUMMER15", v)
	}
	if v.GetDiscountType() != promotionv1.DiscountType_DISCOUNT_TYPE_PERCENT || v.GetDiscountValue() != 15 || v.GetMinSpend() != 200000 || v.GetMaxDiscount() != 50000 {
		t.Errorf("discount %v of %d, min spend %d, max %d; want PERCENT 15, 200000, 50000", v.GetDiscountType(), v.GetDiscountValue(), v.GetMinSpend(), v.GetMaxDiscount())
	}
	if v.GetQuota() != 100 || v.GetUsed() != 4 {
		t.Errorf("used %d of %d, want 4 of 100", v.GetUsed(), v.GetQuota())
	}
	if !v.GetStartsAt().AsTime().Equal(starts) || !v.GetEndsAt().AsTime().Equal(ends) {
		t.Errorf("window = %v to %v, want %v to %v", v.GetStartsAt().AsTime(), v.GetEndsAt().AsTime(), starts, ends)
	}
}

func TestListMyVouchersAnswersTheExpiry(t *testing.T) {
	r := startRig(t, rigOpts{})
	seeded := seedOwned(t, r, "NEWU-A", "user-a", nil)

	resp, err := r.vc.ListMyVouchers(authCtx(t, "user-a"), &promotionv1.ListMyVouchersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetVouchers()) != 1 {
		t.Fatalf("vouchers = %v, want [NEWU-A]", codesOfProto(resp.GetVouchers()))
	}
	v := resp.GetVouchers()[0]
	if !v.GetStartsAt().AsTime().Equal(seeded.StartsAt) || !v.GetEndsAt().AsTime().Equal(seeded.EndsAt) {
		t.Errorf("window = %v to %v, want %v to %v", v.GetStartsAt().AsTime(), v.GetEndsAt().AsTime(), seeded.StartsAt, seeded.EndsAt)
	}
}
