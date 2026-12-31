// Package upstream holds the gRPC clients the gateway routes to. The gateway is
// a pure router (Rule 2): it owns no data and no business logic — only these
// connections to the services that do.
package upstream

import (
	"fmt"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	aiv1 "github.com/buidangphuc/agora/packages/go/gen/platform/ai/v1"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	recommendationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/recommendation/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

const (
	keepaliveTime    = 30 * time.Second
	keepaliveTimeout = 10 * time.Second
)

// Clients is the routing table: one gRPC client per upstream service.
type Clients struct {
	conns []*grpc.ClientConn

	Search   searchv1.SearchServiceClient
	Listing  listingv1.ListingServiceClient
	Identity identityv1.AuthServiceClient
	Address  identityv1.AddressServiceClient
	// Session is the identity service's SessionService (active sessions + login history),
	// reached at the same gRPC endpoint as AuthService/AddressService.
	Session      identityv1.SessionServiceClient
	AccountAdmin identityv1.AccountAdminServiceClient
	Privacy      identityv1.PrivacyServiceClient
	Staff        identityv1.StaffServiceClient
	Engagement   engagementv1.EngagementServiceClient
	Cart         orderv1.CartServiceClient
	Order        orderv1.OrderServiceClient
	Payment      paymentv1.PaymentServiceClient
	Chat         chatv1.ChatServiceClient
	AI           aiv1.AIServiceClient
	// AIChat is ai's ChatService (StreamChat token streaming), distinct from
	// Chat (the chat service's buyer↔seller messaging on the same contract).
	AIChat chatv1.ChatServiceClient
	// Recommendation is ai's RecommendationService (online serving of the
	// offline-built ranking artifacts), reached at the same gRPC endpoint as AI.
	Recommendation recommendationv1.RecommendationServiceClient
	// Voucher and FlashSale are the promotion service's two services (shop/platform
	// vouchers + time-boxed flash-sale campaigns), reached at the same gRPC endpoint.
	Voucher   promotionv1.VoucherServiceClient
	FlashSale promotionv1.FlashSaleServiceClient
	// Notification is the notification service's NotificationService (bell feed +
	// price-drop/back-in-stock alert subscriptions).
	Notification notificationv1.NotificationServiceClient
	// Subscription is the promotion service's SubscriptionService (seller plans +
	// entitlements), reached at the same gRPC endpoint as Voucher/FlashSale.
	Subscription promotionv1.SubscriptionServiceClient
	// Sponsored is the promotion service's SponsoredService (sponsored ad campaigns +
	// sponsored slots), reached at the same gRPC endpoint as Voucher/FlashSale.
	Sponsored promotionv1.SponsoredServiceClient
	Xu        promotionv1.XuServiceClient
	// AnalyticsQuery is the analytics service's AnalyticsQueryService (seller-dashboard
	// read-model queries over the warehouse).
	AnalyticsQuery analyticsv1.AnalyticsQueryServiceClient
	// Referral and Sharing are the referral service's two services, reached at the same
	// gRPC endpoint. Verification and Audit each have their own.
	Referral     referralv1.ReferralServiceClient
	Verification verificationv1.VerificationServiceClient
	Sharing      sharingv1.SharingServiceClient
	Audit        auditv1.AuditServiceClient
	Labeling     evalv1.LabelingServiceClient
	EvalAdmin    evalv1.EvalAdminServiceClient
	Feedback     evalv1.FeedbackServiceClient
	Shop         shopv1.ShopServiceClient
	Logistics    logisticsv1.LogisticsServiceClient
}

// connectParams bounds the reconnect backoff by the dial timeout. grpc-go's
// default (up to 120 s) leaves a recreated upstream (new IP) unreachable for tens
// of seconds; a short cap makes the next attempt re-resolve DNS and reach it.
func connectParams(timeout time.Duration) grpc.ConnectParams {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	bo := backoff.DefaultConfig
	bo.BaseDelay = 200 * time.Millisecond
	bo.MaxDelay = timeout
	return grpc.ConnectParams{Backoff: bo, MinConnectTimeout: timeout}
}

// dialOptions are the options every upstream connection is created with.
func dialOptions(timeout time.Duration) []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithConnectParams(connectParams(timeout)),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: keepaliveTime, Timeout: keepaliveTimeout}),
	}
}

// Addr names one upstream and the address it is dialled at.
type Addr struct {
	Name    string
	Address string
}

// Dial creates (lazy) gRPC connections to the upstream services. dialTimeout
// (DIAL_TIMEOUT_SECONDS) bounds the reconnect backoff. A service name absent from
// addrs gets a connection that fails calls with Unavailable.
func Dial(dialTimeout time.Duration, addrs []Addr) (*Clients, error) {
	// The gateway is the single edge that dials every upstream (Rules 1 & 2), so
	// one otelgrpc client stats handler here emits per-service gRPC RED metrics
	// (request count + duration histogram, labelled by rpc.service/method/status)
	// for the whole platform — no per-service /metrics endpoint needed. It records
	// into the global MeterProvider, which is the SDK no-op unless OTEL_ENABLED=true.
	opts := dialOptions(dialTimeout)
	c := &Clients{}
	var err error
	byName := make(map[string]*grpc.ClientConn, len(addrs))
	for _, a := range addrs {
		conn, err := grpc.NewClient(a.Address, opts...)
		if err != nil {
			c.Close()
			return nil, fmt.Errorf("dial %s %s: %w", a.Name, a.Address, err)
		}
		c.conns = append(c.conns, conn)
		byName[a.Name] = conn
	}
	conn := func(name string) *grpc.ClientConn {
		if err != nil {
			return nil
		}
		if byName[name] != nil {
			return byName[name]
		}
		cc, derr := grpc.NewClient("passthrough:///"+name+".unconfigured", opts...)
		if derr != nil {
			err = fmt.Errorf("no upstream address for %s: %w", name, derr)
			return nil
		}
		c.conns = append(c.conns, cc)
		byName[name] = cc
		return cc
	}
	searchConn := conn("search")
	listingConn := conn("listing")
	identityConn := conn("identity")
	engagementConn := conn("engagement")
	orderConn := conn("order")
	paymentConn := conn("payment")
	chatConn := conn("chat")
	aiConn := conn("ai")
	recConn := conn("recommendation")
	promotionConn := conn("promotion")
	notificationConn := conn("notification")
	analyticsConn := conn("analytics")
	referralConn := conn("referral")
	verificationConn := conn("verification")
	auditConn := conn("audit")
	evalConn := conn("eval")
	shopConn := conn("shop")
	logisticsConn := conn("logistics")
	if err != nil {
		c.Close()
		return nil, err
	}

	c.Search = searchv1.NewSearchServiceClient(searchConn)
	c.Listing = listingv1.NewListingServiceClient(listingConn)
	c.Identity = identityv1.NewAuthServiceClient(identityConn)
	c.Address = identityv1.NewAddressServiceClient(identityConn)
	c.Session = identityv1.NewSessionServiceClient(identityConn)
	c.AccountAdmin = identityv1.NewAccountAdminServiceClient(identityConn)
	c.Privacy = identityv1.NewPrivacyServiceClient(identityConn)
	c.Staff = identityv1.NewStaffServiceClient(identityConn)
	c.Engagement = engagementv1.NewEngagementServiceClient(engagementConn)
	c.Cart = orderv1.NewCartServiceClient(orderConn)
	c.Order = orderv1.NewOrderServiceClient(orderConn)
	c.Payment = paymentv1.NewPaymentServiceClient(paymentConn)
	c.Chat = chatv1.NewChatServiceClient(chatConn)
	c.AI = aiv1.NewAIServiceClient(aiConn)
	c.AIChat = chatv1.NewChatServiceClient(aiConn)
	c.Recommendation = recommendationv1.NewRecommendationServiceClient(recConn)
	c.Voucher = promotionv1.NewVoucherServiceClient(promotionConn)
	c.FlashSale = promotionv1.NewFlashSaleServiceClient(promotionConn)
	c.Notification = notificationv1.NewNotificationServiceClient(notificationConn)
	c.Subscription = promotionv1.NewSubscriptionServiceClient(promotionConn)
	c.Sponsored = promotionv1.NewSponsoredServiceClient(promotionConn)
	c.Xu = promotionv1.NewXuServiceClient(promotionConn)
	c.AnalyticsQuery = analyticsv1.NewAnalyticsQueryServiceClient(analyticsConn)
	c.Referral = referralv1.NewReferralServiceClient(referralConn)
	c.Verification = verificationv1.NewVerificationServiceClient(verificationConn)
	c.Sharing = sharingv1.NewSharingServiceClient(referralConn)
	c.Audit = auditv1.NewAuditServiceClient(auditConn)
	c.Labeling = evalv1.NewLabelingServiceClient(evalConn)
	c.EvalAdmin = evalv1.NewEvalAdminServiceClient(evalConn)
	c.Feedback = evalv1.NewFeedbackServiceClient(evalConn)
	c.Shop = shopv1.NewShopServiceClient(shopConn)
	c.Logistics = logisticsv1.NewLogisticsServiceClient(logisticsConn)
	return c, nil
}

// Close shuts the connections down.
func (c *Clients) Close() {
	for _, conn := range c.conns {
		if conn != nil {
			_ = conn.Close()
		}
	}
}
