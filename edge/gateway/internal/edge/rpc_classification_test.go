package edge_test

import (
	"log/slog"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
)

var internalRPCs = []string{
	"platform.ai.v1.AIService/ClassifyTags",
	"platform.ai.v1.AIService/ScreenListing",
	"platform.analytics.v1.AnalyticsQueryService/GetPlatformOrderSummary",
	"platform.analytics.v1.AnalyticsQueryService/ListRecentOrders",
	"platform.audit.v1.AuditService/WriteAuditEvent",
	"platform.eval.v1.EvalAdminService/RecordEvalRun",
	"platform.identity.v1.AccountMailService/IssueAccountMail",
	"platform.identity.v1.ConsentLookupService/GetUserConsent",
	"platform.identity.v1.PublicProfileService/GetPublicProfiles",
	"platform.listing.v1.ListingService/BatchGetReservations",
	"platform.listing.v1.ListingService/CommitReservation",
	"platform.listing.v1.ListingService/ReleaseStock",
	"platform.listing.v1.ListingService/ReserveStock",
	"platform.order.v1.OrderService/GetUserObligations",
	"platform.order.v1.OrderService/HasCompletedOrder",
	"platform.order.v1.OrderService/ListOrderMoney",
	"platform.payment.v1.PaymentService/ChargeSellerFee",
	"platform.payment.v1.PaymentService/CreateAdjustment",
	"platform.payment.v1.PaymentService/GetOrderStatement",
	"platform.payment.v1.PaymentService/GetPayoutObligations",
	"platform.payment.v1.PaymentService/HandleProviderCallback",
	"platform.payment.v1.PaymentService/ListAdjustments",
	"platform.payment.v1.PaymentService/ListReconciliationItems",
	"platform.payment.v1.PaymentService/ListSellerDebts",
	"platform.promotion.v1.FlashSaleService/CommitFlashSaleStock",
	"platform.promotion.v1.FlashSaleService/ReleaseFlashSaleStock",
	"platform.promotion.v1.FlashSaleService/ReserveFlashSaleStock",
	"platform.promotion.v1.VoucherService/BindReservation",
	"platform.promotion.v1.VoucherService/CommitReservation",
	"platform.promotion.v1.VoucherService/ReleaseReservation",
	"platform.promotion.v1.XuService/BindXu",
	"platform.promotion.v1.XuService/GetXuBalance",
	"platform.promotion.v1.XuService/HoldXu",
	"platform.promotion.v1.XuService/ReleaseXu",
	"platform.promotion.v1.XuService/ReturnXu",
	"platform.search.v1.SearchService/GetListingStock",
}

func TestEveryContractRPCIsEitherRoutedOrInternal(t *testing.T) {
	down, clients := newDownUpstream(t)
	key, verifier := jwksVerifier(t)
	f := &cockpitFixture{key: key}
	e := edge.NewEdge(verifier, []string{"listing.read", "search:read"}, 30*time.Second, 0, 100000, 100000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)

	admin := "Bearer " + f.token(t, "admin", "promotion.admin", "insight.view", "audit.view", "referral.view", "referral.decide", "plan.view", "voucher.view", "voucher.edit", "campaign.view", "campaign.edit", "staff.manage", "shop.view", "shop.suspend", "eval.label", "eval.admin", "ai:use", "order.view", "return.view", "return.decide", "order.force_cancel", "cod_flag.view", "cod_flag.decide", "kyc.view", "kyc.open_document", "kyc.decide", "user.view", "user.set_status", "payout.view", "payout.decide", "refund.view", "refund.decide", "xu.view", "moderation.view", "moderation.decide", "report.view", "report.decide", "review.view", "review.hide", "dispute.view", "dispute.decide", "shipment.view", "shipment.edit")
	callers := []struct {
		name   string
		header map[string]string
	}{
		{"anonymous", nil},
		{"buyer", map[string]string{"Authorization": "Bearer " + f.token(t, "listing.read", "order.read")}},
		{"admin", map[string]string{"Authorization": admin}},
	}
	var inContracts []string
	for _, rpc := range contractMethods() {
		method := rpcPath(rpc)
		inContracts = append(inContracts, method)
		if !slices.Contains(internalRPCs, method) {
			code, _ := postEmptyRequest(t, srv, rpc, callers[2].header)
			if down.callsTo(method) == 0 {
				t.Errorf("%s is not listed as internal and answers an admin %d without an upstream call", method, code)
			}
			continue
		}
		for _, caller := range callers {
			if code, _ := postEmptyRequest(t, srv, rpc, caller.header); routedAtTheEdge(code) {
				t.Errorf("internal %s answers %d to the %s caller, want 404 or 501", method, code, caller.name)
			}
		}
		if n := down.callsTo(method); n != 0 {
			t.Errorf("internal %s reached the upstream %d times, want never", method, n)
		}
	}
	for _, method := range internalRPCs {
		if !slices.Contains(inContracts, method) {
			t.Errorf("%s is listed as internal but is not in the contracts", method)
		}
	}
}
