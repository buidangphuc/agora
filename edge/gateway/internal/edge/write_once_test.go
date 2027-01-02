package edge_test

import (
	"bytes"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/unitstest"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
)

var repeatableReads = []string{
	"platform.analytics.v1.AnalyticsQueryService/GetAiSurfaceReport",
	"platform.analytics.v1.AnalyticsQueryService/GetChannelFunnel",
	"platform.analytics.v1.AnalyticsQueryService/GetDemandForecast",
	"platform.analytics.v1.AnalyticsQueryService/GetExperimentReadout",
	"platform.analytics.v1.AnalyticsQueryService/GetRecommendationPerformance",
	"platform.analytics.v1.AnalyticsQueryService/GetRetentionCohorts",
	"platform.analytics.v1.AnalyticsQueryService/GetRevenueBreakdown",
	"platform.analytics.v1.AnalyticsQueryService/GetSearchPerformance",
	"platform.analytics.v1.AnalyticsQueryService/GetSellerFunnel",
	"platform.analytics.v1.AnalyticsQueryService/GetStockReport",
	"platform.analytics.v1.AnalyticsQueryService/GetTrackingQualityReport",
	"platform.audit.v1.AuditService/QueryAuditLog",
	"platform.chat.v1.ChatService/GetThreadMessages",
	"platform.chat.v1.ChatService/ListQuickReplies",
	"platform.chat.v1.ChatService/ListThreads",
	"platform.chat.v1.ChatService/SearchMessages",
	"platform.engagement.v1.EngagementService/GetDispute",
	"platform.engagement.v1.EngagementService/GetListingRatingSummary",
	"platform.engagement.v1.EngagementService/GetListingStats",
	"platform.engagement.v1.EngagementService/GetRecentlyViewed",
	"platform.engagement.v1.EngagementService/GetShopRatingSummary",
	"platform.engagement.v1.EngagementService/IsFavorite",
	"platform.engagement.v1.EngagementService/IsFollowing",
	"platform.engagement.v1.EngagementService/ListCollectionItems",
	"platform.engagement.v1.EngagementService/ListCollections",
	"platform.engagement.v1.EngagementService/ListFavorites",
	"platform.engagement.v1.EngagementService/ListFollowedListings",
	"platform.engagement.v1.EngagementService/ListFollowedSellers",
	"platform.engagement.v1.EngagementService/ListHiddenReviews",
	"platform.engagement.v1.EngagementService/ListQuestionsByListing",
	"platform.engagement.v1.EngagementService/ListReports",
	"platform.engagement.v1.EngagementService/ListReviews",
	"platform.eval.v1.EvalAdminService/GetBatchReport",
	"platform.eval.v1.EvalAdminService/GetJudgeAgreement",
	"platform.eval.v1.EvalAdminService/ListLabelerStats",
	"platform.eval.v1.EvalAdminService/ListReviewItems",
	"platform.identity.v1.AccountAdminService/GetAccountStats",
	"platform.identity.v1.AccountAdminService/ListUsers",
	"platform.identity.v1.AddressService/ListAddresses",
	"platform.identity.v1.AuthService/GetMyAccount",
	"platform.identity.v1.AuthService/PeekHandoffCode",
	"platform.identity.v1.PrivacyService/ExportMyData",
	"platform.identity.v1.PrivacyService/GetAccountDeletionStatus",
	"platform.identity.v1.PrivacyService/ListMyConsents",
	"platform.identity.v1.SessionService/ListLoginHistory",
	"platform.identity.v1.SessionService/ListSessions",
	"platform.identity.v1.StaffService/ListStaff",
	"platform.identity.v1.StaffService/ListStaffGroups",
	"platform.identity.v1.StaffService/GetStaff",
	"platform.listing.v1.ListingService/BatchGetListings",
	"platform.listing.v1.ListingService/GetBundle",
	"platform.listing.v1.ListingService/GetCategory",
	"platform.listing.v1.ListingService/GetListing",
	"platform.listing.v1.ListingService/ListBrands",
	"platform.listing.v1.ListingService/ListBundlesBySeller",
	"platform.listing.v1.ListingService/ListCategories",
	"platform.listing.v1.ListingService/ListFeaturedListings",
	"platform.listing.v1.ListingService/ListListings",
	"platform.listing.v1.ListingService/ListModerationQueue",
	"platform.listing.v1.ListingService/ListMyListings",
	"platform.logistics.v1.LogisticsService/GetParcel",
	"platform.logistics.v1.LogisticsService/GetParcelStats",
	"platform.logistics.v1.LogisticsService/GetTracking",
	"platform.logistics.v1.LogisticsService/ListParcels",
	"platform.notification.v1.NotificationService/GetNotificationPrefs",
	"platform.notification.v1.NotificationService/GetUnreadCount",
	"platform.notification.v1.NotificationService/ListAlertSubscriptions",
	"platform.notification.v1.NotificationService/ListNotifications",
	"platform.order.v1.CartService/GetCart",
	"platform.order.v1.OrderService/CalculateShippingFee",
	"platform.order.v1.OrderService/GetDeliveryDetails",
	"platform.order.v1.OrderService/GetOrder",
	"platform.order.v1.OrderService/GetReturnRequest",
	"platform.order.v1.OrderService/GetSagaState",
	"platform.order.v1.OrderService/ListBuyerOrders",
	"platform.order.v1.OrderService/ListOrderUndos",
	"platform.order.v1.OrderService/ListUndoWork",
	"platform.order.v1.OrderService/QuoteUndo",
	"platform.order.v1.OrderService/ListOrdersForStaff",
	"platform.order.v1.OrderService/ListReturnsForStaff",
	"platform.order.v1.OrderService/ListSellerCodFlags",
	"platform.order.v1.OrderService/ListSellerOrders",
	"platform.order.v1.OrderService/PreviewCheckout",
	"platform.payment.v1.PaymentService/GetOrderSettlement",
	"platform.payment.v1.PaymentService/GetOrderStatement",
	"platform.payment.v1.PaymentService/ListAdjustments",
	"platform.payment.v1.PaymentService/ListReconciliationItems",
	"platform.payment.v1.PaymentService/ListSellerDebts",
	"platform.payment.v1.PaymentService/GetPayment",
	"platform.payment.v1.PaymentService/GetPaymentAttempt",
	"platform.payment.v1.PaymentService/GetSellerWallet",
	"platform.payment.v1.PaymentService/GetWalletBalance",
	"platform.payment.v1.PaymentService/ListLedgerEntries",
	"platform.payment.v1.PaymentService/ListPayoutHistory",
	"platform.payment.v1.PaymentService/ListPayouts",
	"platform.payment.v1.PaymentService/ListProviderRefunds",
	"platform.promotion.v1.FlashSaleService/GetActiveFlashSale",
	"platform.promotion.v1.FlashSaleService/GetFlashSaleStock",
	"platform.promotion.v1.FlashSaleService/ListActiveCampaigns",
	"platform.promotion.v1.FlashSaleService/ListCampaigns",
	"platform.promotion.v1.FlashSaleService/ListMyCampaigns",
	"platform.promotion.v1.SponsoredService/ListMyAdCampaigns",
	"platform.promotion.v1.SubscriptionService/GetEntitlements",
	"platform.promotion.v1.SubscriptionService/GetMySubscription",
	"platform.promotion.v1.SubscriptionService/ListPlans",
	"platform.promotion.v1.VoucherService/GetVoucher",
	"platform.promotion.v1.VoucherService/ListMyShopVouchers",
	"platform.promotion.v1.VoucherService/ListMyVouchers",
	"platform.promotion.v1.VoucherService/ListVouchers",
	"platform.promotion.v1.XuService/GetMyXu",
	"platform.promotion.v1.XuService/GetXuLiability",
	"platform.promotion.v1.XuService/ListMyXuEntries",
	"platform.recommendation.v1.RecommendationService/Recommend",
	"platform.referral.v1.ReferralService/GetMyReferral",
	"platform.referral.v1.ReferralService/ListHeldRewards",
	"platform.referral.v1.ReferralService/ListReferralRewards",
	"platform.search.v1.SearchService/ListSavedSearches",
	"platform.search.v1.SearchService/RunSavedSearch",
	"platform.search.v1.SearchService/SearchListings",
	"platform.search.v1.SearchService/Suggest",
	"platform.sharing.v1.SharingService/ListMyShareLinks",
	"platform.sharing.v1.SharingService/ResolveShareLink",
	"platform.shop.v1.ShopService/BatchGetShops",
	"platform.shop.v1.ShopService/GetShop",
	"platform.shop.v1.ShopService/ListMyShops",
	"platform.shop.v1.ShopService/ListShopsForStaff",
	"platform.verification.v1.VerificationService/GetPublicBadges",
	"platform.payment.v1.PaymentService/ListPaymentMethods",
	"platform.verification.v1.VerificationService/GetVerificationStatus",
	"platform.verification.v1.VerificationService/ListKycSubmissions",
}

var moneyAndStockWrites = []string{
	"platform.logistics.v1.LogisticsService/MoveParcel",
	"platform.logistics.v1.LogisticsService/MoveParcels",
	"platform.order.v1.CartService/AddToCart",
	"platform.order.v1.CartService/Reorder",
	"platform.order.v1.OrderService/CancelOrder",
	"platform.order.v1.OrderService/CloseCashClaim",
	"platform.order.v1.OrderService/CloseDisputeHold",
	"platform.order.v1.OrderService/ConfirmCashReceived",
	"platform.order.v1.OrderService/ConfirmReceipt",
	"platform.order.v1.OrderService/CreateGoodwillRefund",
	"platform.order.v1.OrderService/CreateOrder",
	"platform.order.v1.OrderService/CreateReturnRequest",
	"platform.order.v1.OrderService/DecideReturn",
	"platform.order.v1.OrderService/RecordGoodsBack",
	"platform.order.v1.OrderService/ReportCashPaid",
	"platform.order.v1.OrderService/RetryUndoBooking",
	"platform.payment.v1.PaymentService/CreateAdjustment",
	"platform.payment.v1.PaymentService/CreatePayment",
	"platform.payment.v1.PaymentService/ResolvePayout",
	"platform.payment.v1.PaymentService/ProcessMockPayment",
	"platform.payment.v1.PaymentService/RequestPayout",
	"platform.promotion.v1.SponsoredService/CreateAdCampaign",
	"platform.promotion.v1.SponsoredService/RecordAdClick",
	"platform.promotion.v1.SubscriptionService/Subscribe",
	"platform.promotion.v1.VoucherService/DeleteVoucher",
	"platform.promotion.v1.VoucherService/SaveVoucher",
	"platform.promotion.v1.VoucherService/UnsaveVoucher",
	"platform.promotion.v1.VoucherService/ValidateAndReserve",
	"platform.referral.v1.ReferralService/RedeemReferral",
	"platform.referral.v1.ReferralService/ResolveHeldReward",
}

type downUpstream struct {
	mu    sync.Mutex
	calls map[string]int
	md    map[string]metadata.MD
}

func (d *downUpstream) handle(_ any, stream grpc.ServerStream) error {
	method, _ := grpc.MethodFromServerStream(stream)
	method = strings.TrimPrefix(method, "/")
	md, _ := metadata.FromIncomingContext(stream.Context())
	d.mu.Lock()
	d.calls[method]++
	d.md[method] = md
	d.mu.Unlock()
	return status.Error(codes.Unavailable, "down")
}

func (d *downUpstream) callsTo(method string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls[method]
}

func (d *downUpstream) metadataOf(method string) metadata.MD {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.md[method]
}

func newDownUpstream(t *testing.T) (*downUpstream, *upstream.Clients) {
	t.Helper()
	down := &downUpstream{calls: map[string]int{}, md: map[string]metadata.MD{}}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.UnknownServiceHandler(down.handle))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	var addrs []upstream.Addr
	for _, name := range unitstest.Upstreams(t, unitstest.Map(t)) {
		addrs = append(addrs, upstream.Addr{Name: name, Address: lis.Addr().String()})
	}
	clients, err := upstream.Dial(time.Second, addrs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clients.Close)
	return down, clients
}

func contractMethods() []protoreflect.MethodDescriptor {
	var out []protoreflect.MethodDescriptor
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(fd.Package()), "platform.") {
			return true
		}
		for i := range fd.Services().Len() {
			methods := fd.Services().Get(i).Methods()
			for j := range methods.Len() {
				out = append(out, methods.Get(j))
			}
		}
		return true
	})
	return out
}

func rpcPath(md protoreflect.MethodDescriptor) string {
	return string(md.Parent().FullName()) + "/" + string(md.Name())
}

func routedAtTheEdge(code int) bool {
	return code != http.StatusNotFound && code != http.StatusNotImplemented
}

func postEmptyRequest(t *testing.T, srv *httptest.Server, md protoreflect.MethodDescriptor, header map[string]string) (int, string) {
	t.Helper()
	contentType, body := "application/proto", []byte{}
	if md.IsStreamingServer() || md.IsStreamingClient() {
		contentType, body = "application/connect+proto", make([]byte, 5)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/"+rpcPath(md), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", contentType)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(raw)
}

func TestOnlyRepeatableReadsAreRetriedOnUnavailable(t *testing.T) {
	const retryMax = 2
	down, clients := newDownUpstream(t)
	key, verifier := jwksVerifier(t)
	bearer := "Bearer " + (&cockpitFixture{key: key}).token(t, "admin", "promotion.admin", "insight.view", "audit.view", "referral.view", "referral.decide", "plan.view", "voucher.view", "voucher.edit", "campaign.view", "campaign.edit", "staff.manage", "shop.view", "shop.suspend",
		"eval.label", "eval.admin", "ai:use",
		"order.view", "return.view", "return.decide", "order.force_cancel", "cod_flag.view", "cod_flag.decide", "kyc.view", "kyc.open_document", "kyc.decide", "user.view", "user.set_status", "payout.view", "payout.decide", "wallet.view", "wallet.adjust", "refund.view", "refund.decide", "xu.view", "moderation.view", "moderation.decide", "report.view", "report.decide", "review.view", "review.hide", "dispute.view", "dispute.decide", "shipment.view", "shipment.edit")
	e := edge.NewEdge(verifier, nil, 30*time.Second, retryMax, 100000, 100000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)

	want := map[string]int{}
	for _, method := range repeatableReads {
		want[method] = retryMax + 1
	}
	for _, method := range moneyAndStockWrites {
		if want[method] != 0 {
			t.Fatalf("%s is listed as a read and as a write", method)
		}
		want[method] = 1
	}

	t.Run("rpc", func(t *testing.T) {
		for _, md := range contractMethods() {
			method := rpcPath(md)
			t.Run(method, func(t *testing.T) {
				t.Parallel()
				code, body := postEmptyRequest(t, srv, md, map[string]string{"Authorization": bearer})
				calls, listed := down.callsTo(method), want[method] != 0
				routed := routedAtTheEdge(code)
				switch {
				case !routed && listed:
					t.Fatalf("answered %d, want it routed", code)
				case !routed && calls != 0:
					t.Fatalf("answered %d after %d upstream calls, want none", code, calls)
				case !routed:
					return
				}
				if !strings.Contains(body, `"unavailable"`) {
					t.Fatalf("answered %d %s, want the unavailable of the upstream", code, body)
				}
				if wanted := max(want[method], 1); calls != wanted {
					t.Fatalf("reached the upstream %d times, want %d", calls, wanted)
				}
			})
		}
	})
	for method := range want {
		if down.callsTo(method) == 0 {
			t.Errorf("%s never reached the upstream: not in the contracts", method)
		}
	}
}

func TestStaffChangesAreSentOnce(t *testing.T) {
	down, clients := newDownUpstream(t)
	key, verifier := jwksVerifier(t)
	bearer := "Bearer " + (&cockpitFixture{key: key}).token(t, "staff.manage")
	e := edge.NewEdge(verifier, nil, 30*time.Second, 2, 100000, 100000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	changes := []string{"CreateStaff", "SetStaffGroups", "CreateStaffGroup", "UpdateStaffGroup", "ArchiveStaffGroup", "EndStaff", "RestoreStaff", "ResetStaffPassword", "SetOwner"}
	for _, md := range contractMethods() {
		method := rpcPath(md)
		name, ok := strings.CutPrefix(method, "platform.identity.v1.StaffService/")
		if !ok || !slices.Contains(changes, name) {
			continue
		}
		_, body := postEmptyRequest(t, srv, md, map[string]string{"Authorization": bearer})
		if !strings.Contains(body, `"unavailable"`) || down.callsTo(method) != 1 {
			t.Errorf("%s = %s after %d calls, want one unavailable call", name, body, down.callsTo(method))
		}
		changes = slices.DeleteFunc(changes, func(c string) bool { return c == name })
	}
	if len(changes) != 0 {
		t.Errorf("not in the contracts: %v", changes)
	}
}
