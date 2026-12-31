package edge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/edge/gateway/internal/events"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// maxBeaconBytes caps the request body a browser beacon may send. Telemetry is
// small; anything larger is a malformed/abusive request.
const maxBeaconBytes = 64 * 1024

// maxBatchItems caps the number of events sent in a single batched array.
const maxBatchItems = 100

// trackBeacon is the browser beacon shape (see packages/web/analytics/src/schema.ts).
// It carries behavioral context ONLY — never authenticated identity, which the
// edge attaches via the envelope principal (contract forbids PII in payload).
type trackBeacon struct {
	Type          string            `json:"type"`
	ListingID     string            `json:"listingId"`
	SessionID     string            `json:"sessionId"`
	AnonymousID   string            `json:"anonymousId"`
	Path          string            `json:"path"`
	Referrer      string            `json:"referrer"`
	Position      uint32            `json:"position"`
	Query         string            `json:"query"`
	PlacementID   string            `json:"placementId"`
	ImpressionID  string            `json:"impressionId"`
	ModelVersion  string            `json:"modelVersion"`
	Properties    map[string]string `json:"properties"`
	Currency      string            `json:"currency"`
	Value         int64             `json:"value"`
	Price         int64             `json:"price"`
	Quantity      uint32            `json:"quantity"`
	TransactionID string            `json:"transactionId"`
	Coupon        string            `json:"coupon"`
	ItemCategory  string            `json:"itemCategory"`
	ItemListID    string            `json:"itemListId"`
	ItemListName  string            `json:"itemListName"`
	EventGroupID  string            `json:"eventGroupId"`
	ShippingTier  string            `json:"shippingTier"`
	PaymentType   string            `json:"paymentType"`
	EventID       string            `json:"eventId"`
	GaClientID    string            `json:"gaClientId"`
}

// beaconEventTypes maps the beacon's lowercase action name to its EventType.
// An unknown/empty type is rejected (nothing is produced).
var beaconEventTypes = func() map[string]analyticsv1.EventType {
	types := map[string]analyticsv1.EventType{
		"view_item":      analyticsv1.EventType_EVENT_TYPE_VIEW,
		"select_item":    analyticsv1.EventType_EVENT_TYPE_CLICK,
		"view_item_list": analyticsv1.EventType_EVENT_TYPE_IMPRESSION,
	}
	for number := range analyticsv1.EventType_name {
		if t := analyticsv1.EventType(number); t != analyticsv1.EventType_EVENT_TYPE_UNSPECIFIED {
			types[enumtext.Of(t)] = t
		}
	}
	return types
}()

var reExposureValue = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)

// Per-field bounds (characters). An event breaking any of them is dropped.
const (
	maxIDChars        = 128 // listingId, sessionId, anonymousId, placementId, ...
	maxPathChars      = 512 // path, referrer
	maxQueryChars     = 256 // query
	maxPropKeys       = 20
	maxPropKeyChars   = 40
	maxPropValueChars = 256
	maxCurrencyChars  = 8
	maxFreeTextChars  = 128
)

// nsTrack is the fixed UUID namespace for deterministic envelope event ids.
var nsTrack = uuid.MustParse("6f0d5f6e-3c1b-5a43-9a7e-2b8c4d1e9f10")

var (
	reEmail     = regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)
	rePhone     = regexp.MustCompile(`(?:\+84|\b0)(?:[\s.]?\d){9}\b`)
	reLongDigit = regexp.MustCompile(`\d{13,}`)
)

// scrubText masks personal data in free text: emails, VN phone numbers and long
// digit runs. Prices, listing ids and other short numbers are kept.
func scrubText(s string) string {
	s = reEmail.ReplaceAllString(s, "[email]")
	s = rePhone.ReplaceAllString(s, "[phone]")
	return reLongDigit.ReplaceAllString(s, "[number]")
}

func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func cleanText(s string, n int) string { return scrubText(clipRunes(s, n)) }

// scrubReferrer reduces a referrer to scheme://host/path. A value that does not
// parse to an absolute URL becomes empty.
func scrubReferrer(ref string) string {
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + u.Path
}

func known[E enumtext.Enum](text string) bool {
	_, ok := enumtext.Parse[E](text)
	return ok
}

// validateBeacon applies the per-event type and bounds rules.
func validateBeacon(b *trackBeacon) error {
	et, ok := beaconEventTypes[strings.ToLower(strings.TrimSpace(b.Type))]
	if !ok {
		return jsonError("unknown event type")
	}
	if et == analyticsv1.EventType_EVENT_TYPE_AI_INTERACTION {
		if len(b.Properties) != 2 || !known[analyticsv1.AiSurface](b.Properties["surface"]) || !known[analyticsv1.AiAction](b.Properties["action"]) {
			return jsonError("invalid ai_interaction properties")
		}
	}
	if et == analyticsv1.EventType_EVENT_TYPE_EXPERIMENT_EXPOSURE {
		if len(b.Properties) != 2 || !reExposureValue.MatchString(b.Properties["flag"]) || !reExposureValue.MatchString(b.Properties["variant"]) {
			return jsonError("invalid experiment_exposure properties")
		}
	}
	for _, f := range []string{
		b.ListingID, b.SessionID, b.AnonymousID, b.PlacementID, b.ImpressionID,
		b.ModelVersion, b.EventGroupID, b.TransactionID,
	} {
		if utf8.RuneCountInString(f) > maxIDChars {
			return jsonError("field too long")
		}
	}
	if utf8.RuneCountInString(b.Path) > maxPathChars || utf8.RuneCountInString(b.Referrer) > maxPathChars {
		return jsonError("path too long")
	}
	if utf8.RuneCountInString(b.Query) > maxQueryChars {
		return jsonError("query too long")
	}
	if len(b.Properties) > maxPropKeys {
		return jsonError("too many properties")
	}
	for k, v := range b.Properties {
		if utf8.RuneCountInString(k) > maxPropKeyChars || utf8.RuneCountInString(v) > maxPropValueChars {
			return jsonError("property too long")
		}
	}
	return nil
}

// envelopeEventID derives the deterministic envelope event_id from the visitor
// and the client-supplied eventId. Empty means "mint a random one": no valid
// UUID eventId, or no visitor key (anonymous without an anonymousId).
func envelopeEventID(b *trackBeacon, p *commonv1.Principal) string {
	if _, err := uuid.Parse(b.EventID); err != nil {
		return ""
	}
	var visitor string
	switch {
	case p.GetType() != commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS && p.GetId() != "":
		visitor = p.GetId()
	case b.AnonymousID != "":
		visitor = "anon:" + b.AnonymousID
	default:
		return ""
	}
	return uuid.NewSHA1(nsTrack, []byte(visitor+"|"+strings.ToLower(b.EventID))).String()
}

// trackResponse is the 202 body of POST /api/track.
type trackResponse struct {
	Accepted int `json:"accepted"`
	Dropped  int `json:"dropped"`
}

// HandleTrack builds the pure edge-telemetry collector: parse the beacon (single
// or a small batch), validate each event on its own (invalid ones are dropped),
// scrub free text, map each beacon to a TrackingEvent, stamp the edge-resolved
// principal on the envelope, and forward to Kafka. It answers 202 with the
// accepted/dropped counts, or 400 when nothing in the body is valid. It holds
// no business logic and owns no analytics storage (Rule 2). Delivery is
// best-effort: a produce error is logged and the beacon still counts as accepted
// so a dropped beacon never surfaces to the user.
func HandleTrack(e *Edge, pub events.AnalyticsPublisher, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		beacons, code, err := readBeacons(w, r)
		if err != nil {
			http.Error(w, err.Error(), code)
			return
		}

		principal := e.beaconPrincipal(r) //nolint:contextcheck
		items := toTrackItems(beacons, principal, newConsentState(parseConsentCookie(r)))
		if len(items) == 0 {
			http.Error(w, "no valid event", http.StatusBadRequest)
			return
		}

		e.publishTracked(r.Context(), pub, logger, items, principal, trackRequestID(r))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(trackResponse{Accepted: len(items), Dropped: len(beacons) - len(items)})
	}
}

type trackItem struct {
	ev      *analyticsv1.TrackingEvent
	eventID string
}

func readBeacons(w http.ResponseWriter, r *http.Request) ([]trackBeacon, int, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBeaconBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, http.StatusRequestEntityTooLarge, jsonError("beacon too large")
		}
		return nil, http.StatusBadRequest, jsonError("read body")
	}
	beacons, err := parseBeacons(body)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	return beacons, http.StatusOK, nil
}

func toTrackItems(beacons []trackBeacon, principal *commonv1.Principal, consent *analyticsv1.ConsentState) []trackItem {
	items := make([]trackItem, 0, len(beacons))
	for i := range beacons {
		b := &beacons[i]
		if err := validateBeacon(b); err != nil {
			continue
		}
		items = append(items, trackItem{ev: toTrackingEvent(b, consent), eventID: envelopeEventID(b, principal)})
	}
	return items
}

func toTrackingEvent(b *trackBeacon, consent *analyticsv1.ConsentState) *analyticsv1.TrackingEvent {
	return &analyticsv1.TrackingEvent{
		EventType:     beaconEventTypes[strings.ToLower(strings.TrimSpace(b.Type))],
		ListingId:     b.ListingID,
		SessionId:     b.SessionID,
		AnonymousId:   b.AnonymousID,
		PagePath:      scrubText(b.Path),
		Referrer:      scrubReferrer(b.Referrer),
		Position:      b.Position,
		SearchQuery:   scrubText(b.Query),
		Properties:    scrubProperties(b.Properties),
		PlacementId:   b.PlacementID,
		ImpressionId:  b.ImpressionID,
		ModelVersion:  b.ModelVersion,
		Currency:      cleanText(b.Currency, maxCurrencyChars),
		Value:         b.Value,
		Price:         b.Price,
		Quantity:      b.Quantity,
		TransactionId: b.TransactionID,
		Coupon:        cleanText(b.Coupon, maxFreeTextChars),
		ItemCategory:  cleanText(b.ItemCategory, maxFreeTextChars),
		ItemListId:    cleanText(b.ItemListID, maxFreeTextChars),
		ItemListName:  cleanText(b.ItemListName, maxFreeTextChars),
		EventGroupId:  b.EventGroupID,
		ShippingTier:  shippingTierName(b.ShippingTier), //nolint:staticcheck
		PaymentType:   paymentTypeName(b.PaymentType),   //nolint:staticcheck
		DeliveryTier:  deliveryTier(b.ShippingTier),
		PaymentMethod: paymentMethod(b.PaymentType),
		GaClientId:    consentedClientID(b.GaClientID, consent),
		Consent:       consent,
	}
}

func deliveryTier(name string) analyticsv1.ShippingTier {
	return analyticsv1.ShippingTier(analyticsv1.ShippingTier_value["SHIPPING_TIER_"+name])
}

func paymentMethod(name string) paymentv1.PaymentMethod {
	return paymentv1.PaymentMethod(paymentv1.PaymentMethod_value["PAYMENT_METHOD_"+name])
}

func shippingTierName(name string) string {
	if deliveryTier(name) == analyticsv1.ShippingTier_SHIPPING_TIER_UNSPECIFIED {
		return ""
	}
	return name
}

func paymentTypeName(name string) string {
	if paymentMethod(name) == paymentv1.PaymentMethod_PAYMENT_METHOD_UNSPECIFIED {
		return ""
	}
	return name
}

func scrubProperties(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = scrubText(v)
	}
	return out
}

func consentedClientID(id string, consent *analyticsv1.ConsentState) string {
	if !consent.GetAnalytics() || len(id) > maxGaClientIDLen {
		return ""
	}
	return id
}

func trackRequestID(r *http.Request) string {
	if id := requestIDFrom(r.Context()); id != "" {
		return id
	}
	return sanitizeRequestID(strings.TrimSpace(r.Header.Get("X-Request-Id")))
}

func (e *Edge) publishTracked(ctx context.Context, pub events.AnalyticsPublisher, logger *slog.Logger, items []trackItem, principal *commonv1.Principal, requestID string) {
	for _, it := range items {
		pctx, cancel := context.WithTimeout(ctx, e.trackTimeout)
		err := pub.PublishTrackingEvent(pctx, it.ev, principal, requestID, it.eventID)
		cancel()
		if err != nil {
			// Best-effort: log and keep going; the browsing action must not fail.
			logger.WarnContext(ctx, "publish tracking event",
				"event_type", it.ev.GetEventType().String(),
				"listing_id", it.ev.GetListingId(),
				"err", err,
			)
		}
	}
}

// parseBeacons accepts either a single beacon object or a small JSON array of
// them. An empty payload or empty array is malformed.
func parseBeacons(body []byte) ([]trackBeacon, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, jsonError("empty body")
	}
	if strings.HasPrefix(trimmed, "[") {
		var batch []trackBeacon
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, jsonError("malformed body")
		}
		if len(batch) == 0 {
			return nil, jsonError("empty batch")
		}
		if len(batch) > maxBatchItems {
			return nil, jsonError("batch exceeds max items")
		}
		return batch, nil
	}
	var single trackBeacon
	if err := json.Unmarshal(body, &single); err != nil {
		return nil, jsonError("malformed body")
	}
	return []trackBeacon{single}, nil
}

type beaconParseError string

func (e beaconParseError) Error() string { return string(e) }

func jsonError(msg string) error { return beaconParseError(msg) }

// beaconPrincipal resolves the caller's Principal for a beacon. A browser
// sendBeacon cannot set an Authorization header, so the edge also honors the
// `session` cookie (the same JWT the identity service signs); no/invalid credential
// yields the anonymous principal with the configured public scopes.
func (e *Edge) beaconPrincipal(r *http.Request) *commonv1.Principal {
	p := &commonv1.Principal{
		Id:     anonymousID,
		Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS,
		Scopes: e.publicScopes,
	}

	tok := bearerToken(r.Header.Get("Authorization"))
	if tok == "" {
		if c, err := r.Cookie(sessionCookie); err == nil {
			tok = strings.TrimSpace(c.Value)
		}
	}
	if tok == "" {
		return p
	}

	claims, err := e.verifyToken(tok)
	if err != nil {
		return p
	}
	p.Id = claims.Subject
	p.Type = principalType(claims.Type)
	p.Scopes = claims.Scopes
	return p
}

// sessionCookie is the cookie the web app stores its JWT in (buyer
// SESSION_COOKIE). Kept here so beacons carrying only a cookie still attribute.
const sessionCookie = "session"

func principalType(t string) commonv1.PrincipalType {
	switch auth.PrincipalType(strings.ToLower(strings.TrimSpace(t))) {
	case auth.TypeUser:
		return commonv1.PrincipalType_PRINCIPAL_TYPE_USER
	case auth.TypeService:
		return commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE
	default:
		return commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS
	}
}
