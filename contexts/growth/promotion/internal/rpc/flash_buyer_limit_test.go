package rpc_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/flashsale"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func seedLimited(t *testing.T, r *rig, limit int64) store.FlashSaleCampaign {
	t.Helper()
	c, err := r.campaigns.Create(t.Context(), store.FlashSaleCampaign{
		ListingID: "l1", SalePrice: 90000, StockCap: 10, PerBuyerLimit: limit,
		StartsAt: time.Now().Add(-time.Hour), EndsAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	return c
}

func reserveReqFor(buyer, id string, c store.FlashSaleCampaign, qty int64) *promotionv1.ReserveFlashSaleStockRequest {
	req := reserveReq(id, c, qty)
	req.BuyerId = buyer
	return req
}

func TestALimitedCampaignRefusesAnUnnamedBuyer(t *testing.T) {
	f := startHoldServer(t, nil)
	limited, open := seedLimited(t, f.rig, 2), seedLimited(t, f.rig, 0)
	if _, err := f.fc.ReserveFlashSaleStock(orderSvc(t), reserveReq("r1", limited, 1)); code(err) != codes.InvalidArgument || !strings.Contains(status.Convert(err).Message(), "buyer_id") {
		t.Fatalf("got %v, want InvalidArgument naming buyer_id", err)
	}
	if left := f.remaining(t, limited); left != 10 {
		t.Errorf("remaining = %d, want 10: the refused call holds units", left)
	}
	if r, err := f.fc.ReserveFlashSaleStock(orderSvc(t), reserveReq("r2", open, 1)); err != nil || !r.GetReserved() {
		t.Fatalf("campaign without a limit: %v %v", r, err)
	}
	if r, err := f.fc.ReserveFlashSaleStock(orderSvc(t), reserveReqFor("buyer-1", "r3", limited, 11)); err != nil || r.GetReserved() || r.GetReason() != "buyer_limit" {
		t.Fatalf("over the limit and the stock: %v %v, want buyer_limit first", r, err)
	}
}

func TestTheActiveSaleIsAnsweredForTheUserWhoAsks(t *testing.T) {
	f := startHoldServer(t, nil)
	c := seedLimited(t, f.rig, 2)
	req := &promotionv1.GetActiveFlashSaleRequest{ListingId: "l1"}
	hold := func(id string) {
		t.Helper()
		if r, err := f.fc.ReserveFlashSaleStock(orderSvc(t), reserveReqFor("buyer-1", id, c, 1)); err != nil || !r.GetReserved() {
			t.Fatalf("reserve %s: %v %v", id, r, err)
		}
	}
	buyer := func() *promotionv1.GetActiveFlashSaleResponse {
		t.Helper()
		r, err := f.fc.GetActiveFlashSale(buyerCtx(t), req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	hold("r1")
	if r := buyer(); !r.GetActive() || r.BuyerRemaining == nil || r.GetBuyerRemaining() != 1 {
		t.Fatalf("one unit left: %v", r)
	}
	hold("r2")
	if r := buyer(); r.GetActive() || r.GetCampaign() != nil {
		t.Fatalf("nothing left: %v, want no active sale", r)
	}
	for name, ctx := range map[string]func() (*promotionv1.GetActiveFlashSaleResponse, error){
		"visitor": func() (*promotionv1.GetActiveFlashSaleResponse, error) {
			return f.fc.GetActiveFlashSale(anonCtx(t), req)
		},
		"service": func() (*promotionv1.GetActiveFlashSaleResponse, error) {
			return f.fc.GetActiveFlashSale(orderSvc(t), req)
		},
	} {
		r, err := ctx()
		if err != nil || !r.GetActive() || r.GetCampaign().GetPerBuyerLimit() != 2 || r.BuyerRemaining != nil {
			t.Errorf("%s: %v %v, want the public limit 2 and no buyer_remaining", name, r, err)
		}
	}
	if r, err := f.fc.GetActiveFlashSale(authCtx(t, "buyer-2", "listing.read"), req); err != nil || r.GetBuyerRemaining() != 2 {
		t.Errorf("another buyer: %v %v, want 2 left", r, err)
	}
}

func TestTheLimitIsStoredAndEdited(t *testing.T) {
	pool := newPostgres(t)
	logger := slog.New(slog.DiscardHandler)
	svc := flashsale.New(store.NewPostgresFlashSaleRepository(pool), store.NewPostgresFlashHoldRepository(pool), nil, owned(), auditx.NewGate(&recordingAudit{}, logger), logger)
	fc := promotionv1.NewFlashSaleServiceClient(serve(t, logger, rpc.NewVoucherHandler(nil, logger), rpc.NewFlashSaleHandler(svc, logger), rpc.NewSubscriptionHandler(nil, logger), rpc.NewSponsoredHandler(nil, logger), rpc.NewXuHandler(nil, 1, nil)))
	req := createReq("l1", "key-limit-0001")
	req.PerBuyerLimit = 2
	created, err := fc.CreateCampaign(adminCtx(t), req)
	if err != nil || created.GetCampaign().GetPerBuyerLimit() != 2 {
		t.Fatalf("create: %v %v", created, err)
	}
	updated, err := fc.UpdateCampaign(adminCtx(t), &promotionv1.UpdateCampaignRequest{
		CampaignId: created.GetCampaign().GetId(), SalePrice: req.SalePrice, StockCap: req.StockCap,
		StartsAt: req.StartsAt, EndsAt: req.EndsAt, PerBuyerLimit: 3,
	})
	if err != nil || updated.GetCampaign().GetPerBuyerLimit() != 3 {
		t.Fatalf("update: %v %v", updated, err)
	}
	mine := createReq("l1", "")
	mine.PerBuyerLimit = 4
	if got, err := fc.CreateCampaign(sellerCtx(t), mine); err != nil || got.GetCampaign().GetPerBuyerLimit() != 4 {
		t.Fatalf("seller create: %v %v", got, err)
	}
	listed, err := fc.ListCampaigns(adminCtx(t), &promotionv1.ListCampaignsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{}
	for _, c := range listed.GetCampaigns() {
		got[c.GetPerBuyerLimit()] = true
	}
	if len(got) != 2 || !got[3] || !got[4] {
		t.Errorf("listed limits = %v, want 3 and 4", got)
	}
}

func TestANegativeLimitIsRefused(t *testing.T) {
	c := newCampaignRig(t)
	req := createReq("l1", "key-limit-0002")
	req.PerBuyerLimit = -1
	if _, err := c.fc.CreateCampaign(adminCtx(t), req); code(err) != codes.InvalidArgument || !strings.Contains(status.Convert(err).Message(), "per_buyer_limit") {
		t.Fatalf("create: %v, want InvalidArgument naming per_buyer_limit", err)
	}
	if n := c.cf.count(); n != 0 {
		t.Fatalf("%d campaigns exist, want 0", n)
	}
	id := c.seed(t, "l1", time.Hour, 2*time.Hour)
	if _, err := c.fc.UpdateCampaign(adminCtx(t), &promotionv1.UpdateCampaignRequest{
		CampaignId: id, SalePrice: 40000, StockCap: 5, StartsAt: req.StartsAt, EndsAt: req.EndsAt, PerBuyerLimit: -1,
	}); code(err) != codes.InvalidArgument || !strings.Contains(status.Convert(err).Message(), "per_buyer_limit") {
		t.Fatalf("update: %v, want InvalidArgument naming per_buyer_limit", err)
	}
	if got := c.list(t).GetCampaigns(); len(got) != 1 || got[0].GetSalePrice() != 50000 {
		t.Errorf("campaigns = %v, want the seeded one unchanged", got)
	}
}

func TestTheSameKeyWithAnotherLimitIsAMismatch(t *testing.T) {
	c := newCampaignRig(t)
	req := createReq("l1", "key-limit-0003")
	req.PerBuyerLimit = 2
	if _, err := c.fc.CreateCampaign(adminCtx(t), req); err != nil {
		t.Fatal(err)
	}
	req.PerBuyerLimit = 3
	if _, err := c.fc.CreateCampaign(adminCtx(t), req); code(err) != codes.AlreadyExists {
		t.Fatalf("got %v, want AlreadyExists", err)
	}
}
