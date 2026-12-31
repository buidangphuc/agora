package warehouse

// EventType is the stored name of a tracking event.
type EventType string

// The event types.
const (
	EventUnspecified        EventType = "unspecified"
	EventView               EventType = "view"
	EventClick              EventType = "click"
	EventAddToCart          EventType = "add_to_cart"
	EventImpression         EventType = "impression"
	EventRemoveFromCart     EventType = "remove_from_cart"
	EventBeginCheckout      EventType = "begin_checkout"
	EventApplyPromotion     EventType = "apply_promotion"
	EventSearchFilter       EventType = "search_filter"
	EventFavorite           EventType = "favorite"
	EventShare              EventType = "share"
	EventViewCart           EventType = "view_cart"
	EventAddShippingInfo    EventType = "add_shipping_info"
	EventAddPaymentInfo     EventType = "add_payment_info"
	EventPurchase           EventType = "purchase"
	EventSignUp             EventType = "sign_up"
	EventLogin              EventType = "login"
	EventFollowSeller       EventType = "follow_seller"
	EventReferralRedeem     EventType = "referral_redeem"
	EventDailyCheckIn       EventType = "daily_check_in"
	EventAlertSubscribe     EventType = "alert_subscribe"
	EventAiInteraction      EventType = "ai_interaction"
	EventExperimentExposure EventType = "experiment_exposure"
)

// PrincipalType is the stored kind of the actor of an event.
type PrincipalType string

// The principal types.
const (
	PrincipalUnspecified PrincipalType = "unspecified"
	PrincipalAnonymous   PrincipalType = "anonymous"
	PrincipalUser        PrincipalType = "user"
	PrincipalService     PrincipalType = "service"
)

// OrderFactStatus says what an order_facts row records.
type OrderFactStatus string

// The order fact states.
const (
	OrderFactPaid      OrderFactStatus = "PAID"
	OrderFactCancelled OrderFactStatus = "CANCELLED"
	OrderFactRefunded  OrderFactStatus = "REFUNDED"
)

// AnonUserKeyPrefix starts the user_key of a visitor that no account is stitched to.
const AnonUserKeyPrefix = "anon:"
