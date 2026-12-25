package order

import (
	"context"
	"errors"
	"slices"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const (
	shopScope     = promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP
	platformScope = promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM
)

type scriptedPromo struct {
	*routePromo
	answers map[string]*promotionv1.ValidateAndReserveResponse
}

func (p scriptedPromo) ValidateAndReserve(_ context.Context, in *promotionv1.ValidateAndReserveRequest, _ ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	p.reserves = append(p.reserves, in)
	if a, ok := p.answers[in.GetCode()]; ok {
		return a, nil
	}
	return nil, status.Error(codes.Unavailable, "promotion down")
}

func resolveScripted(t *testing.T, slots voucherSlots, answers map[string]*promotionv1.ValidateAndReserveResponse) (scriptedPromo, resolvedVouchers, error) {
	t.Helper()
	p := scriptedPromo{routePromo: newRoutePromo(nil), answers: answers}
	out, err := routeSvc(t, p).resolveVouchers(context.Background(), routeInput(slots, twoGroups(300000, 200000)))
	return p, out, err
}

func TestVoucherCountsOnlyInASlotOfItsScopeAndShop(t *testing.T) {
	const wrongSlot = promotionv1.VoucherRefusal_VOUCHER_REFUSAL_WRONG_SLOT
	for _, tc := range []struct {
		name         string
		platformSlot bool
		answer       *promotionv1.ValidateAndReserveResponse
		valid        bool
		discount     int64
		refusal      promotionv1.VoucherRefusal
		released     bool
	}{
		{name: "own shop", answer: &promotionv1.ValidateAndReserveResponse{Valid: true, Scope: shopScope, SellerId: "A", DiscountAmount: 700}, valid: true, discount: 700},
		{name: "voucher of another shop", answer: &promotionv1.ValidateAndReserveResponse{Valid: true, Scope: shopScope, SellerId: "B", DiscountAmount: 700}, refusal: wrongSlot, released: true},
		{name: "shop not named", answer: &promotionv1.ValidateAndReserveResponse{Valid: true, Scope: shopScope, DiscountAmount: 700}, valid: true, discount: 700},
		{name: "no scope in a shop slot", answer: &promotionv1.ValidateAndReserveResponse{Valid: true, SellerId: "A", DiscountAmount: 700}, refusal: wrongSlot, released: true},
		{name: "no scope in the platform slot", platformSlot: true, answer: &promotionv1.ValidateAndReserveResponse{Valid: true, DiscountAmount: 700}, refusal: wrongSlot, released: true},
		{name: "negative discount", answer: &promotionv1.ValidateAndReserveResponse{Valid: true, Scope: shopScope, SellerId: "A", DiscountAmount: -5}, valid: true},
		{name: "refused", answer: &promotionv1.ValidateAndReserveResponse{Refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_EXPIRED, Scope: shopScope, SellerId: "A", DiscountAmount: 700}, refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_EXPIRED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slots, hold := voucherSlots{shops: []shopVoucherSlot{{sellerID: "A", code: "CODE"}}}, "shop:chk_1:A"
			if tc.platformSlot {
				slots, hold = voucherSlots{platformCode: "CODE"}, "platform:chk_1"
			}

			p, out, err := resolveScripted(t, slots, map[string]*promotionv1.ValidateAndReserveResponse{"CODE": tc.answer})

			if err != nil {
				t.Fatal(err)
			}
			got := out.shops["A"]
			if tc.platformSlot {
				got = out.platform
			}
			if got.valid != tc.valid || got.discount != tc.discount || got.refusal != tc.refusal {
				t.Errorf("outcome = %+v, want valid %v, discount %d, refusal %s", got, tc.valid, tc.discount, tc.refusal)
			}
			var wantHolds, wantReleased []string
			if tc.valid {
				wantHolds = []string{hold}
			}
			if tc.released {
				wantReleased = []string{hold}
			}
			if !slices.Equal(out.holds, wantHolds) || !slices.Equal(p.released, wantReleased) {
				t.Errorf("holds %v, released %v; want %v and %v", out.holds, p.released, wantHolds, wantReleased)
			}
		})
	}
}

func TestEmptyShopVoucherSlotAsksNothing(t *testing.T) {
	p, out, err := resolveScripted(t, voucherSlots{shops: []shopVoucherSlot{{sellerID: "A"}}}, nil)
	if err != nil || len(p.calls()) != 0 || len(out.shops) != 0 || len(out.holds) != 0 {
		t.Fatalf("calls %v, outcome %+v, err %v; want nothing", p.calls(), out, err)
	}
}

func TestPlatformVoucherCodeReplacesTheLegacyOne(t *testing.T) {
	p, out, err := resolveScripted(t, voucherSlots{platformCode: "P", legacyCode: "L"}, map[string]*promotionv1.ValidateAndReserveResponse{
		"P": {Valid: true, Scope: platformScope, DiscountAmount: 100},
		"L": {Valid: true, Scope: platformScope, DiscountAmount: 900},
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls := p.calls(); len(calls) != 1 || calls[0].GetCode() != "P" || out.platform.code != "P" || out.platform.discount != 100 {
		t.Fatalf("calls %v, platform %+v; want one call for P", calls, out.platform)
	}
}

func TestVoucherOutageReportsEveryHoldThatMayExist(t *testing.T) {
	_, out, err := resolveScripted(t, voucherSlots{shops: []shopVoucherSlot{{sellerID: "A", code: "SHOP"}}, platformCode: "DOWN"},
		map[string]*promotionv1.ValidateAndReserveResponse{"SHOP": {Valid: true, Scope: shopScope, SellerId: "A", DiscountAmount: 700}})
	if !errors.Is(err, ErrPromotionUnavailable) {
		t.Fatalf("err = %v, want ErrPromotionUnavailable", err)
	}
	if want := []string{"shop:chk_1:A", "platform:chk_1"}; !slices.Equal(out.holds, want) {
		t.Fatalf("holds = %v, want %v", out.holds, want)
	}
}
