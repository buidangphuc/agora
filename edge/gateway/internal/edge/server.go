package edge

import (
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"connectrpc.com/grpcreflect"

	"github.com/buidangphuc/agora/edge/gateway/internal/events"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	"github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1/aiv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1/analyticsv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1/auditv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1/chatv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1/engagementv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1/evalv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1/listingv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1/logisticsv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1/notificationv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/order/v1/orderv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1/paymentv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1/promotionv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/recommendation/v1/recommendationv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1/referralv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/search/v1/searchv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1/sharingv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1/shopv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1/verificationv1connect"
)

const defaultReadMaxBytes = 4 << 20

// NewMux builds the edge HTTP handler: one Connect handler per contract service
// (each speaking gRPC + gRPC-web + JSON), all wrapped with the edge interceptor
// chain (request-id, auth, logging, rate-limit). Handlers forward to upstream
// gRPC services — no business logic here (Rule 2). analytics is the edge
// telemetry producer backing POST /api/track (Kafka when enabled, else no-op).
func NewMux(clients *upstream.Clients, e *Edge, analytics events.AnalyticsPublisher, cockpit CockpitConfig, logger *slog.Logger) *http.ServeMux {
	opts := connect.WithHandlerOptions(connect.WithInterceptors(e.Interceptors(logger)...), connect.WithReadMaxBytes(defaultReadMaxBytes))
	mux := http.NewServeMux()

	authPath, authHandler := identityv1connect.NewAuthServiceHandler(NewAuthForwarder(clients.Identity, e), opts)
	mux.Handle(authPath, authHandler)

	addrPath, addrHandler := identityv1connect.NewAddressServiceHandler(NewAddressForwarder(clients.Address, e), opts)
	mux.Handle(addrPath, addrHandler)

	sessionPath, sessionHandler := identityv1connect.NewSessionServiceHandler(NewSessionForwarder(clients.Session, e), opts)
	mux.Handle(sessionPath, sessionHandler)

	accountAdminPath, accountAdminHandler := identityv1connect.NewAccountAdminServiceHandler(NewAccountAdminForwarder(clients.AccountAdmin, e), opts)
	mux.Handle(accountAdminPath, accountAdminHandler)

	staffPath, staffHandler := identityv1connect.NewStaffServiceHandler(NewStaffForwarder(clients.Staff, e), opts)
	mux.Handle(staffPath, staffHandler)

	privacyPath, privacyHandler := identityv1connect.NewPrivacyServiceHandler(NewPrivacyForwarder(clients.Privacy, e), opts)
	mux.Handle(privacyPath, privacyHandler)

	searchPath, searchHandler := searchv1connect.NewSearchServiceHandler(NewSearchForwarder(clients.Search, e), opts)
	mux.Handle(searchPath, searchHandler)

	listingPath, listingHandler := listingv1connect.NewListingServiceHandler(NewListingForwarder(clients.Listing, e), opts)
	mux.Handle(listingPath, listingHandler)

	engagementPath, engagementHandler := engagementv1connect.NewEngagementServiceHandler(NewEngagementForwarder(clients.Engagement, e), opts)
	mux.Handle(engagementPath, engagementHandler)

	cartPath, cartHandler := orderv1connect.NewCartServiceHandler(NewCartForwarder(clients.Cart, e), opts)
	mux.Handle(cartPath, cartHandler)

	orderPath, orderHandler := orderv1connect.NewOrderServiceHandler(NewOrderForwarder(clients.Order, e), opts)
	mux.Handle(orderPath, orderHandler)

	paymentPath, paymentHandler := paymentv1connect.NewPaymentServiceHandler(NewPaymentForwarder(clients.Payment, e), opts)
	mux.Handle(paymentPath, paymentHandler)
	mux.Handle(paymentv1connect.PaymentServiceChargeSellerFeeProcedure, http.NotFoundHandler())

	// Every ChatService request (StreamChat and the unary chat RPCs) is capped:
	// an oversized message is refused with resource_exhausted before the handler.
	streamMax := e.streamMaxBytes
	if streamMax <= 0 {
		streamMax = defaultStreamMaxBytes
	}
	chatPath, chatHandler := chatv1connect.NewChatServiceHandler(NewChatForwarder(clients.Chat, clients.AIChat, e), opts, connect.WithReadMaxBytes(streamMax))
	mux.Handle(chatPath, chatHandler)

	aiPath, aiHandler := aiv1connect.NewAIServiceHandler(NewAIForwarder(clients.AI, e), opts)
	mux.Handle(aiPath, aiHandler)

	recPath, recHandler := recommendationv1connect.NewRecommendationServiceHandler(NewRecommendationForwarder(clients.Recommendation, e), opts)
	mux.Handle(recPath, recHandler)

	voucherPath, voucherHandler := promotionv1connect.NewVoucherServiceHandler(NewVoucherForwarder(clients.Voucher, e), opts)
	mux.Handle(voucherPath, voucherHandler)

	flashSalePath, flashSaleHandler := promotionv1connect.NewFlashSaleServiceHandler(NewFlashSaleForwarder(clients.FlashSale, e), opts)
	mux.Handle(flashSalePath, flashSaleHandler)

	notificationPath, notificationHandler := notificationv1connect.NewNotificationServiceHandler(NewNotificationForwarder(clients.Notification, e), opts)
	mux.Handle(notificationPath, notificationHandler)

	subscriptionPath, subscriptionHandler := promotionv1connect.NewSubscriptionServiceHandler(NewSubscriptionForwarder(clients.Subscription, e), opts)
	mux.Handle(subscriptionPath, subscriptionHandler)

	sponsoredPath, sponsoredHandler := promotionv1connect.NewSponsoredServiceHandler(NewSponsoredForwarder(clients.Sponsored, e), opts)
	mux.Handle(sponsoredPath, sponsoredHandler)

	xuPath, xuHandler := promotionv1connect.NewXuServiceHandler(NewXuForwarder(clients.Xu, e), opts)
	mux.Handle(xuPath, xuHandler)

	analyticsQueryPath, analyticsQueryHandler := analyticsv1connect.NewAnalyticsQueryServiceHandler(NewAnalyticsQueryForwarder(clients.AnalyticsQuery, e), opts)
	mux.Handle(analyticsQueryPath, analyticsQueryHandler)

	referralPath, referralHandler := referralv1connect.NewReferralServiceHandler(NewReferralForwarder(clients.Referral, e), opts)
	mux.Handle(referralPath, referralHandler)

	verificationPath, verificationHandler := verificationv1connect.NewVerificationServiceHandler(NewVerificationForwarder(clients.Verification, e), opts)
	mux.Handle(verificationPath, verificationHandler)

	sharingPath, sharingHandler := sharingv1connect.NewSharingServiceHandler(NewSharingForwarder(clients.Sharing, e), opts)
	mux.Handle(sharingPath, sharingHandler)

	auditPath, auditHandler := auditv1connect.NewAuditServiceHandler(NewAuditForwarder(clients.Audit, e), opts)
	mux.Handle(auditPath, auditHandler)

	labelingPath, labelingHandler := evalv1connect.NewLabelingServiceHandler(NewLabelingForwarder(clients.Labeling, e), opts)
	mux.Handle(labelingPath, labelingHandler)

	evalAdminPath, evalAdminHandler := evalv1connect.NewEvalAdminServiceHandler(NewEvalAdminForwarder(clients.EvalAdmin, e), opts)
	mux.Handle(evalAdminPath, evalAdminHandler)

	feedbackPath, feedbackHandler := evalv1connect.NewFeedbackServiceHandler(NewFeedbackForwarder(clients.Feedback, e), opts)
	mux.Handle(feedbackPath, feedbackHandler)

	shopPath, shopHandler := shopv1connect.NewShopServiceHandler(NewShopForwarder(clients.Shop, e), opts)
	mux.Handle(shopPath, shopHandler)

	logisticsPath, logisticsHandler := logisticsv1connect.NewLogisticsServiceHandler(NewLogisticsForwarder(clients.Logistics, e), opts)
	mux.Handle(logisticsPath, logisticsHandler)

	// Reflection is a development aid: mounted only when the edge reflection setting is on
	// (config refuses it in staging/production).
	if e.reflection {
		reflector := grpcreflect.NewStaticReflector(
			identityv1connect.AuthServiceName,
			identityv1connect.AddressServiceName,
			identityv1connect.SessionServiceName,
			identityv1connect.AccountAdminServiceName,
			identityv1connect.StaffServiceName,
			identityv1connect.PrivacyServiceName,
			searchv1connect.SearchServiceName,
			listingv1connect.ListingServiceName,
			engagementv1connect.EngagementServiceName,
			orderv1connect.CartServiceName,
			orderv1connect.OrderServiceName,
			paymentv1connect.PaymentServiceName,
			chatv1connect.ChatServiceName,
			aiv1connect.AIServiceName,
			recommendationv1connect.RecommendationServiceName,
			promotionv1connect.VoucherServiceName,
			promotionv1connect.FlashSaleServiceName,
			promotionv1connect.SubscriptionServiceName,
			promotionv1connect.SponsoredServiceName,
			promotionv1connect.XuServiceName,
			notificationv1connect.NotificationServiceName,
			analyticsv1connect.AnalyticsQueryServiceName,
			referralv1connect.ReferralServiceName,
			verificationv1connect.VerificationServiceName,
			sharingv1connect.SharingServiceName,
			auditv1connect.AuditServiceName,
			evalv1connect.LabelingServiceName,
			evalv1connect.EvalAdminServiceName,
			evalv1connect.FeedbackServiceName,
			shopv1connect.ShopServiceName,
			logisticsv1connect.LogisticsServiceName,
		)
		mux.Handle(grpcreflect.NewHandlerV1(reflector))
		mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))
	}

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Edge telemetry collector: a browser beacon becomes a TrackingEvent on the
	// `analytics.events` topic. Pure edge concern (validate → stamp principal →
	// produce), the same class as auth resolution and rate limiting (Rule 2).
	mux.Handle("POST /api/track", e.edgeHTTP(HandleTrack(e, analytics, logger), "POST /api/track", e.trackLimiter, logger))
	callback := e.edgeHTTP(HandlePaymentCallback(e, clients.Payment), paymentCallbackRoute, e.callbackLimiter, logger)
	mux.Handle("GET "+paymentCallbackRoute, callback)
	mux.Handle("POST "+paymentCallbackRoute, callback)
	mux.Handle("GET /api/session/principal", e.edgeHTTP(HandleSessionPrincipal(e), "GET /api/session/principal", e.limiter, logger))

	// Real-time SSE Multiplexing & Cockpit Metrics (Golden Demo Spine).
	// The cockpit handler is admin-gated; it queries Prometheus (fixed PromQL),
	// the analytics service (admin RPCs) and Jaeger (fixed query) server-side and shapes
	// the results — it never exposes raw upstream payloads to the browser.
	mux.Handle(liveEventsRoute, e.edgeHTTP(NewSSEHandler(e, GlobalBroker, clients.Chat, logger), liveEventsRoute, e.limiter, logger))
	mux.Handle("/api/admin/metrics", e.edgeHTTP(NewCockpitHandler(e, cockpit, clients.AnalyticsQuery), "/api/admin/metrics", e.limiter, logger))

	return mux
}
