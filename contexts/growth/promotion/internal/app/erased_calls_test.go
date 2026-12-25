package app_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type goneSellersListing struct {
	listingv1.UnimplementedListingServiceServer
}

func (goneSellersListing) GetListing(context.Context, *listingv1.GetListingRequest) (*listingv1.GetListingResponse, error) {
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{Id: "l1", SellerId: "gone", Price: 100000}}, nil
}

func TestCallsWithTheTokenOfAnErasedUserAreNotFoundAndStoreNothing(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listings := grpc.NewServer()
	listingv1.RegisterListingServiceServer(listings, goneSellersListing{})
	go func() { _ = listings.Serve(ln) }()
	t.Cleanup(listings.Stop)

	url := migratedURL(t)
	pool := openPool(t, url)
	s := promoSettings(testkit.FreePort(t), url, deadBroker)
	s.Upstream.DomainAddr = ln.Addr().String()
	s.Erasure.TombstoneSecret = "app-test-secret"
	r := start(t, s)
	waitServing(t, r)
	m := hmac.New(sha256.New, []byte("app-test-secret"))
	m.Write([]byte("gone"))
	if _, err := pool.Exec(t.Context(), `INSERT INTO promotion_erased_users (user_hmac, erased_at) VALUES ($1, now())`, hex.EncodeToString(m.Sum(nil))); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code, scope, discount_type, discount_value, quota) VALUES ('v1', 'SALE', 2, 2, 1000, 10)`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context30(t)
	defer cancel()
	seller := withPrincipal(ctx, "gone", "user", "listing.write")
	vouchers, subs := promotionv1.NewVoucherServiceClient(r.conn), promotionv1.NewSubscriptionServiceClient(r.conn)
	flash, ads := promotionv1.NewFlashSaleServiceClient(r.conn), promotionv1.NewSponsoredServiceClient(r.conn)
	calls := map[string]func() error{
		"CreateVoucher": func() error { _, err := vouchers.CreateVoucher(seller, shopVoucher("GONE")); return err },
		"ValidateAndReserve": func() error {
			_, err := vouchers.ValidateAndReserve(asOrderService(ctx), &promotionv1.ValidateAndReserveRequest{ReservationId: "r1", Code: "SALE", BuyerId: "gone", CartSubtotal: 5000})
			return err
		},
		"Subscribe": func() error {
			_, err := subs.Subscribe(seller, &promotionv1.SubscribeRequest{PlanId: "plan_pro"})
			return err
		},
		"CreateCampaign": func() error {
			_, err := flash.CreateCampaign(seller, &promotionv1.CreateCampaignRequest{ListingId: "l1", SalePrice: 50000, StockCap: 5,
				StartsAt: timestamppb.New(time.Now()), EndsAt: timestamppb.New(time.Now().Add(time.Hour))})
			return err
		},
		"CreateAdCampaign": func() error {
			_, err := ads.CreateAdCampaign(seller, &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Budget: 10000, Bid: 1000})
			return err
		},
	}
	for name, call := range calls {
		if st := status.Convert(call()); st.Code() != codes.NotFound || st.Message() != "user not found" {
			t.Errorf("%s of the erased user = %v %q, want NotFound %q", name, st.Code(), st.Message(), "user not found")
		}
	}
	var rows int
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM vouchers WHERE seller_id = 'gone') + (SELECT count(*) FROM voucher_reservations WHERE buyer_id = 'gone')
		+ (SELECT count(*) FROM seller_subscriptions WHERE seller_id = 'gone') + (SELECT count(*) FROM flash_sale_campaigns WHERE seller_id = 'gone')
		+ (SELECT count(*) FROM ad_campaigns WHERE seller_id = 'gone')`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Errorf("the calls stored %d rows for the erased user, want 0", rows)
	}
}
