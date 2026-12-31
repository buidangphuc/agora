package edge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"google.golang.org/protobuf/proto"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type tapePublish struct {
	ev        *analyticsv1.TrackingEvent
	principal *commonv1.Principal
	requestID string
	eventID   string
}

type tapePublisher struct {
	t     *testing.T
	calls []tapePublish
	fail  map[string]error
	prev  context.Context
}

func (p *tapePublisher) PublishTrackingEvent(ctx context.Context, ev *analyticsv1.TrackingEvent, principal *commonv1.Principal, requestID, eventID string) error {
	deadline, ok := ctx.Deadline()
	if left := time.Until(deadline); !ok || left <= 0 || left > time.Minute {
		p.t.Errorf("publish deadline: set=%v, %v left", ok, left)
	}
	if ctx.Err() != nil {
		p.t.Errorf("publish context already ended: %v", ctx.Err())
	}
	if p.prev != nil && p.prev.Err() == nil {
		p.t.Error("the previous publish context was not released")
	}
	p.prev = ctx
	p.calls = append(p.calls, tapePublish{ev, principal, requestID, eventID})
	return p.fail[ev.GetListingId()]
}

func (p *tapePublisher) Close() {}

const tapeFullBeacon = `{"type":" View_Item ","listingId":"0912345678","sessionId":"s a@b.co","anonymousId":"0912345679",
"path":"/p?q=a@b.co","referrer":"https://x.io/p?e=a@b.co#h","position":3,"query":"call 0912345678",
"placementId":"pl a@b.co","impressionId":"im a@b.co","modelVersion":"mv a@b.co","properties":{"a@b.co":"a@b.co","n":"1"},
"currency":"VNDVNDVNDVND","value":5,"price":6,"quantity":7,"transactionId":"tx a@b.co","coupon":"cp a@b.co",
"itemCategory":"ic a@b.co","itemListId":"il a@b.co","itemListName":"in a@b.co","eventGroupId":"eg a@b.co",
"shippingTier":"STANDARD","paymentType":"COD","eventId":"5B0D3C1E-6A61-4D8C-8F6B-0A3D6B0C7A11","gaClientId":"ga a@b.co"}`

func tapeFullEvent() *analyticsv1.TrackingEvent {
	return &analyticsv1.TrackingEvent{
		EventType:     analyticsv1.EventType_EVENT_TYPE_VIEW,
		ListingId:     "0912345678",
		SessionId:     "s a@b.co",
		AnonymousId:   "0912345679",
		PagePath:      "/p?q=[email]",
		Referrer:      "https://x.io/p",
		Position:      3,
		SearchQuery:   "call [phone]",
		Properties:    map[string]string{"a@b.co": "[email]", "n": "1"},
		PlacementId:   "pl a@b.co",
		ImpressionId:  "im a@b.co",
		ModelVersion:  "mv a@b.co",
		Currency:      "VNDVNDVN",
		Value:         5,
		Price:         6,
		Quantity:      7,
		TransactionId: "tx a@b.co",
		Coupon:        "cp [email]",
		ItemCategory:  "ic [email]",
		ItemListId:    "il [email]",
		ItemListName:  "in [email]",
		EventGroupId:  "eg a@b.co",
		ShippingTier:  "STANDARD", //nolint:staticcheck
		PaymentType:   "COD",      //nolint:staticcheck
		PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_COD,
		DeliveryTier:  analyticsv1.ShippingTier_SHIPPING_TIER_STANDARD,
		GaClientId:    "ga a@b.co",
		Consent:       &analyticsv1.ConsentState{Analytics: true, Personalization: true, Version: 1},
	}
}

func tapeRequest(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/api/track", strings.NewReader(body))
}

func runTape(t *testing.T, pub *tapePublisher, req *http.Request) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()
	logs := &bytes.Buffer{}
	rec := httptest.NewRecorder()
	e := &Edge{publicScopes: []string{"public"}, trackTimeout: time.Minute}
	HandleTrack(e, pub, slog.New(slog.NewJSONHandler(logs, nil))).ServeHTTP(rec, req)
	var lines []map[string]any
	for dec := json.NewDecoder(logs); dec.More(); {
		var line map[string]any
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		delete(line, "time")
		lines = append(lines, line)
	}
	return rec, lines
}

func TestTrackTapeMapsEveryField(t *testing.T) {
	fields := (&analyticsv1.TrackingEvent{}).ProtoReflect().Descriptor().Fields()
	want := tapeFullEvent()
	for i := range fields.Len() {
		if f := fields.Get(i); !want.ProtoReflect().Has(f) {
			t.Errorf("the expected event leaves %s empty", f.Name())
		}
	}

	pub := &tapePublisher{t: t}
	req := tapeRequest("[" + tapeFullBeacon + "," + tapeFullBeacon + "]")
	req.Header.Set("Cookie", "agora_consent=v=1&a=1&m=0&p=1&ts=1")
	req.Header.Set("X-Request-Id", " req-1 ")
	rec, logs := runTape(t, pub, req)

	if rec.Code != http.StatusAccepted || rec.Body.String() != "{\"accepted\":2,\"dropped\":0}\n" || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("answer = %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	if len(logs) != 0 {
		t.Errorf("logs = %v", logs)
	}
	if len(pub.calls) != 2 {
		t.Fatalf("published %d events, want 2", len(pub.calls))
	}
	anonymous := &commonv1.Principal{Id: "anonymous", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS, Scopes: []string{"public"}}
	for i, c := range pub.calls {
		if !proto.Equal(c.ev, want) {
			t.Errorf("event %d\n got %v\nwant %v", i, c.ev, want)
		}
		if !proto.Equal(c.principal, anonymous) {
			t.Errorf("principal %d = %v", i, c.principal)
		}
		if c.requestID != "req-1" || c.eventID != "26c202e6-294a-5721-be0a-b58ace999725" {
			t.Errorf("ids %d = %q %q", i, c.requestID, c.eventID)
		}
	}
}

func TestTrackTapeWithoutAnalyticsConsentOnlyDropsTheClientID(t *testing.T) {
	pub := &tapePublisher{t: t}
	if rec, _ := runTape(t, pub, tapeRequest(tapeFullBeacon)); rec.Code != http.StatusAccepted {
		t.Fatalf("code = %d", rec.Code)
	}
	want := tapeFullEvent()
	want.GaClientId = ""
	want.Consent = &analyticsv1.ConsentState{}
	if len(pub.calls) != 1 || !proto.Equal(pub.calls[0].ev, want) {
		t.Errorf("published %v\nwant %v", pub.calls, want)
	}
}

func TestTrackTapePublishFailuresAreLoggedAndSkipped(t *testing.T) {
	pub := &tapePublisher{t: t, fail: map[string]error{"a": errors.New("broker down"), "c": errors.New("queue full")}}
	rec, logs := runTape(t, pub, tapeRequest(`[{"type":"view","listingId":"a"},{"type":"nope"},{"type":"click","listingId":"b"},{"type":"share","listingId":"c"}]`))

	if rec.Code != http.StatusAccepted || rec.Body.String() != "{\"accepted\":3,\"dropped\":1}\n" {
		t.Errorf("answer = %d %q", rec.Code, rec.Body.String())
	}
	order := make([]string, 0, len(pub.calls))
	for _, c := range pub.calls {
		order = append(order, c.ev.GetListingId())
	}
	if !slices.Equal(order, []string{"a", "b", "c"}) {
		t.Errorf("publish order = %v", order)
	}
	got, err := json.Marshal(logs)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"err":"broker down","event_type":"EVENT_TYPE_VIEW","level":"WARN","listing_id":"a","msg":"publish tracking event"},` +
		`{"err":"queue full","event_type":"EVENT_TYPE_SHARE","level":"WARN","listing_id":"c","msg":"publish tracking event"}]`
	if string(got) != want {
		t.Errorf("logs\n got %s\nwant %s", got, want)
	}
}

func TestTrackTapeRefusals(t *testing.T) {
	broken := httptest.NewRequest(http.MethodPost, "/api/track", iotest.ErrReader(errors.New("connection reset")))
	cases := []struct {
		name string
		req  *http.Request
		code int
		body string
	}{
		{"too large", tapeRequest(strings.Repeat("x", maxBeaconBytes+1)), http.StatusRequestEntityTooLarge, "beacon too large\n"},
		{"unreadable", broken, http.StatusBadRequest, "read body\n"},
		{"empty", tapeRequest(" \n"), http.StatusBadRequest, "empty body\n"},
		{"malformed object", tapeRequest(`{`), http.StatusBadRequest, "malformed body\n"},
		{"malformed batch", tapeRequest(`[{]`), http.StatusBadRequest, "malformed body\n"},
		{"empty batch", tapeRequest(`[]`), http.StatusBadRequest, "empty batch\n"},
		{"long batch", tapeRequest("[" + strings.Repeat("{},", maxBatchItems) + "{}]"), http.StatusBadRequest, "batch exceeds max items\n"},
		{"nothing valid", tapeRequest(`[{"type":"nope"},{}]`), http.StatusBadRequest, "no valid event\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pub := &tapePublisher{t: t}
			rec, logs := runTape(t, pub, c.req)
			if rec.Code != c.code || rec.Body.String() != c.body {
				t.Errorf("answer = %d %q, want %d %q", rec.Code, rec.Body.String(), c.code, c.body)
			}
			if len(pub.calls) != 0 || len(logs) != 0 {
				t.Errorf("published %d events, logged %v", len(pub.calls), logs)
			}
		})
	}
}

func TestTrackTapePrefersTheRequestIDOfTheContext(t *testing.T) {
	pub := &tapePublisher{t: t}
	req := tapeRequest(`{"type":"view"}`)
	req.Header.Set("X-Request-Id", "from-header")
	runTape(t, pub, req.WithContext(withRequestID(req.Context(), "from-context")))
	if len(pub.calls) != 1 || pub.calls[0].requestID != "from-context" {
		t.Errorf("published %+v", pub.calls)
	}
}
