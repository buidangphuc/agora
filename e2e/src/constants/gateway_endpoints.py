"""gateway Connect/JSON endpoint paths (:8080).

Every call is `POST /<package>.<Service>/<Method>` with `Content-Type:
application/json` and (when authenticated) `Authorization: bearer <token>`.
"""

from __future__ import annotations

HEALTHZ = "/healthz"

# Edge / raw REST handlers (NOT Connect RPCs) served directly by the gateway mux.
TRACK = "/api/track"  # POST browsing beacon -> TrackingEvent on analytics.events
ADMIN_METRICS = "/api/admin/metrics"  # GET shaped CockpitMetricsResponse (Prometheus-sourced)
PROM_RAW_QUERY = "/api/v1/query"  # raw Prometheus query path — must NOT be exposed by the gateway

# platform.identity.v1
AUTH_REGISTER = "/platform.identity.v1.AuthService/Register"
AUTH_LOGIN = "/platform.identity.v1.AuthService/Login"
PRIVACY_RECORD_CONSENT = "/platform.identity.v1.PrivacyService/RecordConsent"
PRIVACY_LIST_MY_CONSENTS = "/platform.identity.v1.PrivacyService/ListMyConsents"
PRIVACY_EXPORT_MY_DATA = "/platform.identity.v1.PrivacyService/ExportMyData"
ADDRESS_CREATE = "/platform.identity.v1.AddressService/CreateAddress"
ADDRESS_LIST = "/platform.identity.v1.AddressService/ListAddresses"
SESSION_LIST = "/platform.identity.v1.SessionService/ListSessions"
SESSION_REVOKE = "/platform.identity.v1.SessionService/RevokeSession"
SESSION_LOGIN_HISTORY = "/platform.identity.v1.SessionService/ListLoginHistory"

# platform.ai.v1 (authorization: port-security-hardening / ai-access-control)
AI_MAGIC_LISTING = "/platform.ai.v1.AIService/MagicListing"
AI_CHAT_COPILOT = "/platform.ai.v1.AIService/ChatCopilot"

# platform.analytics.v1 (seller RPCs: owner or admin only — secure-seller-analytics-and-admin-seed)
ANALYTICS_SELLER_FUNNEL = "/platform.analytics.v1.AnalyticsQueryService/GetSellerFunnel"
ANALYTICS_REVENUE_BREAKDOWN = "/platform.analytics.v1.AnalyticsQueryService/GetRevenueBreakdown"
ANALYTICS_DEMAND_FORECAST = "/platform.analytics.v1.AnalyticsQueryService/GetDemandForecast"

# platform.listing.v1
LISTING_CREATE = "/platform.listing.v1.ListingService/CreateListing"
LISTING_GET = "/platform.listing.v1.ListingService/GetListing"
LISTING_LIST = "/platform.listing.v1.ListingService/ListListings"
LISTING_LIST_MINE = "/platform.listing.v1.ListingService/ListMyListings"
LISTING_CATEGORIES = "/platform.listing.v1.ListingService/ListCategories"
LISTING_RESERVE_STOCK = "/platform.listing.v1.ListingService/ReserveStock"
LISTING_RELEASE_STOCK = "/platform.listing.v1.ListingService/ReleaseStock"
LISTING_UPSERT_STOREFRONT = "/platform.listing.v1.ListingService/UpsertStorefront"
LISTING_GET_IMAGE_UPLOAD_URL = "/platform.listing.v1.ListingService/GetImageUploadUrl"
LISTING_GET_STOREFRONT = "/platform.listing.v1.ListingService/GetStorefront"
LISTING_BATCH_GET_STOREFRONTS = "/platform.listing.v1.ListingService/BatchGetStorefronts"

# platform.search.v1
SEARCH_LISTINGS = "/platform.search.v1.SearchService/SearchListings"
SEARCH_SUGGEST = "/platform.search.v1.SearchService/Suggest"

# platform.recommendation.v1 (surface-recommendations: gateway forwards to ai)
RECOMMENDATION_RECOMMEND = "/platform.recommendation.v1.RecommendationService/Recommend"

# platform.order.v1
CART_GET = "/platform.order.v1.CartService/GetCart"
CART_ADD = "/platform.order.v1.CartService/AddToCart"
CART_UPDATE = "/platform.order.v1.CartService/UpdateCartItem"
CART_CLEAR = "/platform.order.v1.CartService/ClearCart"
ORDER_CREATE = "/platform.order.v1.OrderService/CreateOrder"
ORDER_GET = "/platform.order.v1.OrderService/GetOrder"
ORDER_LIST_BUYER = "/platform.order.v1.OrderService/ListBuyerOrders"
ORDER_UPDATE_STATUS = "/platform.order.v1.OrderService/UpdateOrderStatus"
ORDER_CANCEL = "/platform.order.v1.OrderService/CancelOrder"
ORDER_SAGA_STATE = "/platform.order.v1.OrderService/GetSagaState"
ORDER_FORCE_FAIL_SAGA = "/platform.order.v1.OrderService/ForceFailSaga"
ORDER_RETURN_CREATE = "/platform.order.v1.OrderService/CreateReturnRequest"
ORDER_RETURN_GET = "/platform.order.v1.OrderService/GetReturnRequest"
ORDER_RETURN_UPDATE = "/platform.order.v1.OrderService/UpdateReturnStatus"
ORDER_SHIPMENT_CREATE = "/platform.order.v1.OrderService/CreateShipment"
ORDER_SHIPMENT_TRACKING = "/platform.order.v1.OrderService/GetShipmentTracking"

# platform.payment.v1
PAYMENT_PROCESS_MOCK = "/platform.payment.v1.PaymentService/ProcessMockPayment"
PAYMENT_REFUND = "/platform.payment.v1.PaymentService/RefundPayment"
PAYMENT_WALLET = "/platform.payment.v1.PaymentService/GetSellerWallet"
PAYMENT_PAYOUT_REQUEST = "/platform.payment.v1.PaymentService/RequestPayout"
PAYMENT_PAYOUT_HISTORY = "/platform.payment.v1.PaymentService/ListPayoutHistory"

# platform.engagement.v1
ENGAGEMENT_QA_ASK = "/platform.engagement.v1.EngagementService/AskQuestion"
ENGAGEMENT_QA_ANSWER = "/platform.engagement.v1.EngagementService/AnswerQuestion"
ENGAGEMENT_QA_LIST = "/platform.engagement.v1.EngagementService/ListQuestionsByListing"
ENGAGEMENT_DISPUTE_CREATE = "/platform.engagement.v1.EngagementService/CreateDispute"
ENGAGEMENT_DISPUTE_GET = "/platform.engagement.v1.EngagementService/GetDispute"
ENGAGEMENT_DISPUTE_RESOLVE = "/platform.engagement.v1.EngagementService/ResolveDispute"

# platform.chat.v1 (buyer <-> seller 1:1 messaging, the chat service)
CHAT_GET_OR_CREATE_THREAD = "/platform.chat.v1.ChatService/GetOrCreateThread"
CHAT_LIST_THREADS = "/platform.chat.v1.ChatService/ListThreads"
CHAT_GET_THREAD_MESSAGES = "/platform.chat.v1.ChatService/GetThreadMessages"
CHAT_SEND_MESSAGE = "/platform.chat.v1.ChatService/SendMessage"

# platform.notification.v1
NOTIFICATION_LIST = "/platform.notification.v1.NotificationService/ListNotifications"
NOTIFICATION_UNREAD_COUNT = "/platform.notification.v1.NotificationService/GetUnreadCount"
NOTIFICATION_UPDATE_PREFS = "/platform.notification.v1.NotificationService/UpdateNotificationPrefs"
