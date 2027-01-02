package rpc_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func wantRefusal(t *testing.T, err error, code codes.Code, reason string, meta map[string]string) {
	t.Helper()
	if status.Code(err) != code {
		t.Fatalf("code = %v (%v), want %v", status.Code(err), err, code)
	}
	for _, d := range status.Convert(err).Details() {
		info, ok := d.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		if info.GetDomain() != "promotion.platform" || info.GetReason() != reason {
			t.Fatalf("refusal = %s/%s, want promotion.platform/%s", info.GetDomain(), info.GetReason(), reason)
		}
		if !maps.Equal(info.GetMetadata(), meta) {
			t.Fatalf("metadata = %v, want %v", info.GetMetadata(), meta)
		}
		return
	}
	t.Fatalf("no ErrorInfo on %v, want reason %s", err, reason)
}

func causeVoucher(code string) *promotionv1.CreateVoucherRequest {
	return &promotionv1.CreateVoucherRequest{
		Code:          code,
		Scope:         promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP,
		DiscountType:  promotionv1.DiscountType_DISCOUNT_TYPE_FIXED,
		DiscountValue: 1000,
		Quota:         5,
	}
}

func TestVoucherCodeIsLettersAndDigitsOfThreeTo32(t *testing.T) {
	r := startRig(t, rigOpts{})
	for name, code := range map[string]string{
		"too short":      "AB",
		"too long":       "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456",
		"a hyphen":       "SAVE-10",
		"an inner space": "SAVE 10",
		"accented":       "GIẢM10",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := r.vc.CreateVoucher(sellerCtx(t), causeVoucher(code))
			wantRefusal(t, err, codes.InvalidArgument, "VOUCHER_CODE_INVALID", map[string]string{"min_length": "3", "max_length": "32"})
		})
	}
	res, err := r.vc.CreateVoucher(sellerCtx(t), causeVoucher(" save10 "))
	if err != nil {
		t.Fatalf("CreateVoucher: %v", err)
	}
	if got := res.GetVoucher().GetCode(); got != "SAVE10" {
		t.Fatalf("code = %q, want SAVE10", got)
	}
}

func TestEachVoucherCauseHasItsOwnReason(t *testing.T) {
	r := startRig(t, rigOpts{})
	if _, err := r.vc.CreateVoucher(sellerCtx(t), causeVoucher("TAKEN1")); err != nil {
		t.Fatalf("seed: %v", err)
	}
	cases := map[string]struct {
		mod    func(*promotionv1.CreateVoucherRequest)
		code   codes.Code
		reason string
		meta   map[string]string
	}{
		"taken code":       {func(q *promotionv1.CreateVoucherRequest) { q.Code = "TAKEN1" }, codes.AlreadyExists, "VOUCHER_CODE_TAKEN", nil},
		"per user limit":   {func(q *promotionv1.CreateVoucherRequest) { q.PerUserLimit = -1 }, codes.InvalidArgument, "VOUCHER_PER_USER_LIMIT_INVALID", map[string]string{"max": "1000"}},
		"negative quota":   {func(q *promotionv1.CreateVoucherRequest) { q.Quota = -1 }, codes.InvalidArgument, "VOUCHER_QUOTA_INVALID", nil},
		"no discount type": {func(q *promotionv1.CreateVoucherRequest) { q.DiscountType = 0 }, codes.InvalidArgument, "VOUCHER_DISCOUNT_TYPE_REQUIRED", nil},
		"zero discount":    {func(q *promotionv1.CreateVoucherRequest) { q.DiscountValue = 0 }, codes.InvalidArgument, "VOUCHER_DISCOUNT_VALUE_INVALID", nil},
		"percent above 100": {func(q *promotionv1.CreateVoucherRequest) {
			q.DiscountType, q.DiscountValue = promotionv1.DiscountType_DISCOUNT_TYPE_PERCENT, 101
		}, codes.InvalidArgument, "VOUCHER_PERCENT_ABOVE_MAX", map[string]string{"max": "100"}},
		"negative min spend":    {func(q *promotionv1.CreateVoucherRequest) { q.MinSpend = -1 }, codes.InvalidArgument, "VOUCHER_MIN_SPEND_INVALID", nil},
		"negative max discount": {func(q *promotionv1.CreateVoucherRequest) { q.MaxDiscount = -1 }, codes.InvalidArgument, "VOUCHER_MAX_DISCOUNT_INVALID", nil},
		"ends before start": {func(q *promotionv1.CreateVoucherRequest) {
			q.StartsAt, q.EndsAt = timestamppb.New(time.Now().Add(2*time.Hour)), timestamppb.New(time.Now().Add(time.Hour))
		}, codes.InvalidArgument, "VOUCHER_PERIOD_INVALID", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			q := causeVoucher("FRESH1")
			c.mod(q)
			_, err := r.vc.CreateVoucher(sellerCtx(t), q)
			wantRefusal(t, err, c.code, c.reason, c.meta)
		})
	}
}

func TestAVoucherUpdateRefusalNamesItsCause(t *testing.T) {
	r := startRig(t, rigOpts{})
	limited := seedPublic(t, r, "LIMITED", func(v *store.Voucher) { v.Quota = 10; v.Used = 2 })
	unlimited := seedPublic(t, r, "UNLIMITED", func(v *store.Voucher) { v.Quota = 0 })
	update := func(id string, mod func(*promotionv1.UpdateVoucherRequest)) error {
		q := &promotionv1.UpdateVoucherRequest{VoucherId: id}
		mod(q)
		_, err := r.vc.UpdateVoucher(adminCtx(t), q)
		return err
	}
	quota := func(n int64) func(*promotionv1.UpdateVoucherRequest) {
		return func(q *promotionv1.UpdateVoucherRequest) { q.Quota = &n }
	}
	wantRefusal(t, update(limited.ID, quota(0)), codes.InvalidArgument, "VOUCHER_QUOTA_INVALID", nil)
	wantRefusal(t, update(limited.ID, quota(9)), codes.InvalidArgument, "VOUCHER_QUOTA_BELOW_CURRENT", map[string]string{"quota": "10", "used": "2"})
	wantRefusal(t, update(unlimited.ID, quota(9)), codes.InvalidArgument, "VOUCHER_QUOTA_UNLIMITED", nil)
	wantRefusal(t, update(limited.ID, quota(10)), codes.InvalidArgument, "VOUCHER_NOTHING_TO_CHANGE", nil)
	wantRefusal(t, update(limited.ID, func(q *promotionv1.UpdateVoucherRequest) {
		q.EndsAt = timestamppb.New(time.Now().Add(-time.Hour))
	}), codes.InvalidArgument, "VOUCHER_END_IN_PAST", nil)
}

type raisedFirst struct {
	store.VoucherRepository
}

func (r raisedFirst) Update(ctx context.Context, id string, u store.VoucherUpdate) (store.Voucher, error) {
	if _, err := r.VoucherRepository.Update(ctx, id, store.VoucherUpdate{Quota: 20}); err != nil {
		return store.Voucher{}, err
	}
	return r.VoucherRepository.Update(ctx, id, u)
}

func TestAQuotaRaisedMeanwhileIsTheOneReported(t *testing.T) {
	r := startRig(t, rigOpts{vouchers: raisedFirst{storefake.NewInMemoryVoucherRepository()}})
	v := seedPublic(t, r, "RACED", func(v *store.Voucher) { v.Quota = 10 })
	quota := int64(15)
	_, err := r.vc.UpdateVoucher(adminCtx(t), &promotionv1.UpdateVoucherRequest{VoucherId: v.ID, Quota: &quota})
	wantRefusal(t, err, codes.InvalidArgument, "VOUCHER_QUOTA_BELOW_CURRENT", map[string]string{"quota": "20", "used": "0"})
}

func TestAFlashSaleTakesAVariantOfItsListingOnly(t *testing.T) {
	r := startRig(t, rigOpts{})
	create := func(variant string) (*promotionv1.CreateCampaignResponse, error) {
		return r.fc.CreateCampaign(sellerCtx(t), &promotionv1.CreateCampaignRequest{
			ListingId: "l1", VariantId: variant, SalePrice: 90000, StockCap: 5,
			StartsAt: timestamppb.New(time.Now().Add(time.Hour)), EndsAt: timestamppb.New(time.Now().Add(2 * time.Hour)),
		})
	}
	res, err := create(" v-l1 ")
	if err != nil {
		t.Fatalf("CreateCampaign: %v", err)
	}
	if got := res.GetCampaign().GetVariantId(); got != "v-l1" {
		t.Fatalf("variant_id = %q, want v-l1", got)
	}
	_, err = create("v-l2")
	wantRefusal(t, err, codes.InvalidArgument, "FLASH_SALE_VARIANT_UNKNOWN", nil)
}

func TestTheSaveLimitAndAnOwnVoucherNameTheirCause(t *testing.T) {
	r := startRig(t, rigOpts{})
	own := seedOwned(t, r, "OWN1", "user-a", nil)
	wantRefusal(t, save(authCtx(t, "user-a"), r, own.ID), codes.FailedPrecondition, "VOUCHER_BOUND_TO_YOU", nil)
	for i := range 100 {
		v := seedPublic(t, r, "SAVE"+string(rune('A'+i/26))+string(rune('A'+i%26)), nil)
		if err := save(authCtx(t, "user-a"), r, v.ID); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	last := seedPublic(t, r, "SAVELAST", nil)
	wantRefusal(t, save(authCtx(t, "user-a"), r, last.ID), codes.FailedPrecondition, "VOUCHER_SAVE_LIMIT", map[string]string{"limit": "100"})
}

func TestAVoucherThatCannotBeDeletedNamesItsCause(t *testing.T) {
	r := startRig(t, rigOpts{})
	running := seedPublic(t, r, "RUNNING", nil)
	own := seedOwned(t, r, "OWN2", "user-a", nil)
	del := func(id string) error {
		_, err := r.vc.DeleteVoucher(adminCtx(t), &promotionv1.DeleteVoucherRequest{VoucherId: id})
		return err
	}
	wantRefusal(t, del(running.ID), codes.FailedPrecondition, "VOUCHER_STILL_RUNNING", nil)
	wantRefusal(t, del(own.ID), codes.FailedPrecondition, "VOUCHER_BOUND", nil)
	shop := seedPublic(t, r, "SHOPONLY", func(v *store.Voucher) { v.Scope, v.SellerID = store.VoucherScopeShop, "seller-1" })
	wantRefusal(t, del(shop.ID), codes.FailedPrecondition, "VOUCHER_OF_SHOP", nil)
}

func TestAPreviewBelowTheMinimumSpendSaysTheMinimum(t *testing.T) {
	r := startRig(t, rigOpts{})
	seedPublic(t, r, "MIN50", func(v *store.Voucher) { v.MinSpend = 50000 })
	res, err := r.vc.ValidateAndReserve(authCtx(t, "user-a"), &promotionv1.ValidateAndReserveRequest{
		Code: "MIN50", CartSubtotal: 100, ReservationId: "preview:user-a:1",
	})
	if err != nil {
		t.Fatalf("ValidateAndReserve: %v", err)
	}
	if res.GetRefusal() != promotionv1.VoucherRefusal_VOUCHER_REFUSAL_BELOW_MIN_SPEND || res.GetMinSpend() != 50000 {
		t.Fatalf("refusal = %v min_spend = %d, want BELOW_MIN_SPEND 50000", res.GetRefusal(), res.GetMinSpend())
	}
}

func TestEachAdLimitHasItsOwnReasonAndTheListSendsTheLimits(t *testing.T) {
	r := startRig(t, rigOpts{})
	create := func(budget, bid int64) error {
		_, err := r.ads.CreateAdCampaign(sellerCtx(t), &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Budget: budget, Bid: bid})
		return err
	}
	wantRefusal(t, create(100, 0), codes.InvalidArgument, "AD_BID_TOO_LOW", map[string]string{"min_bid": "1"})
	wantRefusal(t, create(5000, 1001), codes.InvalidArgument, "AD_BID_TOO_HIGH", map[string]string{"max_bid": "1000"})
	wantRefusal(t, create(5001, 500), codes.InvalidArgument, "AD_BUDGET_TOO_HIGH", map[string]string{"max_budget": "5000"})
	wantRefusal(t, create(99, 100), codes.InvalidArgument, "AD_BUDGET_BELOW_BID", map[string]string{"bid": "100"})

	res, err := r.ads.ListMyAdCampaigns(sellerCtx(t), &promotionv1.ListMyAdCampaignsRequest{})
	if err != nil {
		t.Fatalf("ListMyAdCampaigns: %v", err)
	}
	if res.GetMinBid() != 1 || res.GetMaxBid() != 1000 || res.GetMaxBudget() != 5000 {
		t.Fatalf("limits = %d %d %d, want 1 1000 5000", res.GetMinBid(), res.GetMaxBid(), res.GetMaxBudget())
	}
}

func TestAnAdStateRefusalNamesItsCause(t *testing.T) {
	r := startRig(t, rigOpts{})
	ended := seedAd(t, r, store.AdCampaign{SellerID: "seller-1", ListingID: "l1", Budget: 10000, Bid: 500, Status: store.AdCampaignStatusEnded})
	spent := seedAd(t, r, store.AdCampaign{SellerID: "seller-1", ListingID: "l1", Budget: 1000, Spent: 800, Bid: 500, Status: store.AdCampaignStatusPaused})
	_, err := r.ads.PauseAdCampaign(sellerCtx(t), &promotionv1.PauseAdCampaignRequest{CampaignId: ended.ID})
	wantRefusal(t, err, codes.FailedPrecondition, "AD_CAMPAIGN_ENDED", nil)
	_, err = r.ads.ResumeAdCampaign(sellerCtx(t), &promotionv1.ResumeAdCampaignRequest{CampaignId: spent.ID})
	wantRefusal(t, err, codes.FailedPrecondition, "AD_BUDGET_SPENT", map[string]string{"budget": "1000", "spent": "800", "bid": "500"})
}

func TestEachFlashSaleCauseHasItsOwnReason(t *testing.T) {
	r := startRig(t, rigOpts{})
	req := func(mod func(*promotionv1.CreateCampaignRequest)) *promotionv1.CreateCampaignRequest {
		q := &promotionv1.CreateCampaignRequest{
			ListingId: "l1", SalePrice: 90000, StockCap: 5,
			StartsAt: timestamppb.New(time.Now().Add(time.Hour)), EndsAt: timestamppb.New(time.Now().Add(2 * time.Hour)),
		}
		mod(q)
		return q
	}
	cases := map[string]struct {
		mod    func(*promotionv1.CreateCampaignRequest)
		reason string
		meta   map[string]string
	}{
		"price":      {func(q *promotionv1.CreateCampaignRequest) { q.SalePrice = 0 }, "FLASH_SALE_PRICE_INVALID", nil},
		"stock cap":  {func(q *promotionv1.CreateCampaignRequest) { q.StockCap = 0 }, "FLASH_SALE_STOCK_CAP_INVALID", nil},
		"per buyer":  {func(q *promotionv1.CreateCampaignRequest) { q.PerBuyerLimit = -1 }, "FLASH_SALE_BUYER_LIMIT_INVALID", nil},
		"end before": {func(q *promotionv1.CreateCampaignRequest) { q.EndsAt = timestamppb.New(time.Now().Add(time.Minute)) }, "FLASH_SALE_PERIOD_INVALID", nil},
		"end past": {func(q *promotionv1.CreateCampaignRequest) {
			q.StartsAt, q.EndsAt = timestamppb.New(time.Now().Add(-2*time.Hour)), timestamppb.New(time.Now().Add(-time.Hour))
		}, "FLASH_SALE_END_IN_PAST", nil},
		"unknown listing": {func(q *promotionv1.CreateCampaignRequest) { q.ListingId = "nope" }, "FLASH_SALE_LISTING_NOT_FOUND", nil},
		"not below price": {func(q *promotionv1.CreateCampaignRequest) { q.SalePrice = listingPrice }, "FLASH_SALE_PRICE_NOT_BELOW_LISTING", map[string]string{"listing_price": "100000"}},
		"unknown variant": {func(q *promotionv1.CreateCampaignRequest) { q.VariantId = "v-other" }, "FLASH_SALE_VARIANT_UNKNOWN", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := r.fc.CreateCampaign(sellerCtx(t), req(c.mod))
			wantRefusal(t, err, codes.InvalidArgument, c.reason, c.meta)
		})
	}
}

func TestAFlashSaleStateRefusalNamesItsCause(t *testing.T) {
	r := startRig(t, rigOpts{})
	q := &promotionv1.CreateCampaignRequest{
		ListingId: "l1", SalePrice: 90000, StockCap: 5, IdempotencyKey: testIdem,
		StartsAt: timestamppb.New(time.Now().Add(-time.Minute)), EndsAt: timestamppb.New(time.Now().Add(time.Hour)),
	}
	created, err := r.fc.CreateCampaign(adminCtx(t), q)
	if err != nil {
		t.Fatalf("CreateCampaign: %v", err)
	}
	q.StockCap = 6
	_, err = r.fc.CreateCampaign(adminCtx(t), q)
	wantRefusal(t, err, codes.AlreadyExists, "CAMPAIGN_KEY_TAKEN", nil)
	_, err = r.fc.UpdateCampaign(adminCtx(t), &promotionv1.UpdateCampaignRequest{
		CampaignId: created.GetCampaign().GetId(), SalePrice: 80000, StockCap: 5,
		StartsAt: q.StartsAt, EndsAt: q.EndsAt,
	})
	wantRefusal(t, err, codes.FailedPrecondition, "CAMPAIGN_NOT_SCHEDULED", nil)
	if _, err := r.fc.CancelCampaign(context.WithoutCancel(adminCtx(t)), &promotionv1.CancelCampaignRequest{CampaignId: created.GetCampaign().GetId()}); err != nil {
		t.Fatalf("CancelCampaign: %v", err)
	}
}
