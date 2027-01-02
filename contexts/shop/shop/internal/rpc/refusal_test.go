package rpc_test

import (
	"maps"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func wantReason(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != code {
		t.Errorf("code = %v (%v), want %v", st.Code(), err, code)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetDomain() != "shop" || info.GetReason() != reason || !maps.Equal(info.GetMetadata(), metadata) {
				t.Errorf("info = %v, want %s %v", info, reason, metadata)
			}
			return
		}
	}
	t.Errorf("%v has no ErrorInfo, want %s", err, reason)
}

func TestARefusedShopFieldNamesItsReason(t *testing.T) {
	e := newEnv(t)
	shop := e.open("seller-1", "nha-sach")
	update := func(req *shopv1.UpdateShopRequest) error {
		req.ShopId, req.ExpectedVersion = shop.GetShopId(), shop.GetVersion()
		_, err := e.h.UpdateShop(seller("seller-1"), req)
		return err
	}
	str := func(s string) *string { return &s }
	name := map[string]string{"min": "1", "max": "80"}
	tagline := map[string]string{"max": "120"}
	slug := map[string]string{"min": "3", "max": "40"}
	for _, c := range []struct {
		req      *shopv1.UpdateShopRequest
		reason   string
		metadata map[string]string
	}{
		{&shopv1.UpdateShopRequest{Name: str(strings.Repeat("a", 81))}, "SHOP_NAME_LENGTH", name},
		{&shopv1.UpdateShopRequest{Name: str("a\nb")}, "SHOP_NAME_CHARACTERS", nil},
		{&shopv1.UpdateShopRequest{Name: str("Gọi 0912345678")}, "SHOP_NAME_REFUSED", nil},
		{&shopv1.UpdateShopRequest{Tagline: str(strings.Repeat("a", 121))}, "SHOP_TAGLINE_LENGTH", tagline},
		{&shopv1.UpdateShopRequest{Tagline: str("a\tb")}, "SHOP_TAGLINE_CHARACTERS", nil},
		{&shopv1.UpdateShopRequest{Tagline: str("mua tại www.shop.vn")}, "SHOP_TAGLINE_REFUSED", nil},
		{&shopv1.UpdateShopRequest{Slug: str("A B")}, "SLUG_INVALID", slug},
		{&shopv1.UpdateShopRequest{Slug: str("admin")}, "SLUG_RESERVED", nil},
		{&shopv1.UpdateShopRequest{Slug: str("0f8fad5b-d9cb-469f-a165-70867728950e")}, "SLUG_LIKE_ID", nil},
		{&shopv1.UpdateShopRequest{BannerKey: str("other/x.png")}, "BANNER_NOT_OF_SHOP", nil},
	} {
		wantReason(t, update(c.req), codes.InvalidArgument, c.reason, c.metadata)
	}
}

func TestACreatedShopIsScreened(t *testing.T) {
	e := newEnv(t)
	_, err := e.h.CreateShop(seller("seller-1"), &shopv1.CreateShopRequest{Name: "Zalo 0912345678", Province: ha, WardCode: ward})
	wantReason(t, err, codes.InvalidArgument, "SHOP_NAME_REFUSED", nil)
	_, err = e.h.CreateShop(seller("seller-1"), &shopv1.CreateShopRequest{Name: "Nhà Sách", Province: ha, WardCode: "99999"})
	wantReason(t, err, codes.InvalidArgument, "WARD_NOT_IN_PROVINCE", nil)
}

func TestATakenSlugAndAStaleVersionNameTheirReasons(t *testing.T) {
	e := newEnv(t)
	e.open("seller-1", "nha-sach")
	_, err := e.h.CreateShop(seller("seller-2"), &shopv1.CreateShopRequest{Name: "Sách", Slug: "nha-sach", Province: ha, WardCode: ward})
	wantReason(t, err, codes.AlreadyExists, "SLUG_TAKEN", nil)
	shop := e.open("seller-3", "")
	name := "Khác"
	_, err = e.h.UpdateShop(seller("seller-3"), &shopv1.UpdateShopRequest{ShopId: shop.GetShopId(), ExpectedVersion: shop.GetVersion() + 5, Name: &name})
	wantReason(t, err, codes.Aborted, "SHOP_CHANGED", nil)
}

func TestABannerUploadNamesWhatIsWrong(t *testing.T) {
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	upload := func(contentType string, size int64) error {
		_, err := e.h.GetShopImageUploadUrl(seller("seller-1"), &shopv1.GetShopImageUploadUrlRequest{ShopId: id, ContentType: contentType, SizeBytes: size})
		return err
	}
	wantReason(t, upload("image/gif", 10), codes.InvalidArgument, "BANNER_TYPE", nil)
	wantReason(t, upload("image/png", 10<<20+1), codes.InvalidArgument, "BANNER_SIZE", map[string]string{"max_bytes": "10485760"})
}

func TestASuspensionNeedsACodeAndOtherNeedsANote(t *testing.T) {
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	const (
		none  = shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_UNSPECIFIED
		other = shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_OTHER
		fraud = shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_FRAUD
	)
	_, err := e.suspendFor(id, true, none, "hàng giả")
	wantReason(t, err, codes.InvalidArgument, "SUSPEND_REASON_REQUIRED", nil)
	_, err = e.suspendFor(id, true, 99, "")
	wantReason(t, err, codes.InvalidArgument, "SUSPEND_REASON_REQUIRED", nil)
	_, err = e.suspendFor(id, true, other, "  ")
	wantReason(t, err, codes.InvalidArgument, "SUSPEND_NOTE_REQUIRED", nil)
	_, err = e.suspendFor(id, true, fraud, strings.Repeat("ạ", 501))
	wantReason(t, err, codes.InvalidArgument, "SUSPEND_NOTE_LENGTH", map[string]string{"max": "500"})
	_, err = e.suspendFor(id, true, fraud, "a\nb")
	wantReason(t, err, codes.InvalidArgument, "SUSPEND_NOTE_CHARACTERS", nil)

	got, err := e.suspendFor(id, true, fraud, "")
	if err != nil || got.GetSuspendReasonCode() != fraud || got.GetSuspendReason() != "" {
		t.Fatalf("suspended = %v, %v", got, err)
	}
	read, err := e.h.GetShop(seller("seller-1"), &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_ShopId{ShopId: id}})
	if err != nil || read.GetShop().GetSuspendReasonCode() != fraud {
		t.Errorf("the owner reads %v, %v", read.GetShop().GetSuspendReasonCode(), err)
	}
	read, err = e.h.GetShop(visitor(), &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_ShopId{ShopId: id}})
	if err != nil || read.GetShop().GetSuspendReasonCode() != none {
		t.Errorf("a visitor reads %v, %v", read.GetShop().GetSuspendReasonCode(), err)
	}
	lifted, err := e.suspend(id, false, "")
	if err != nil || lifted.GetSuspendReasonCode() != none {
		t.Errorf("code after the lift = %v, %v", lifted.GetSuspendReasonCode(), err)
	}
}
