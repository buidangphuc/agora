package edge

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

var wireFields = map[string]protoreflect.Name{
	"listingId":     "listing_id",
	"sessionId":     "session_id",
	"anonymousId":   "anonymous_id",
	"path":          "page_path",
	"referrer":      "referrer",
	"position":      "position",
	"query":         "search_query",
	"properties":    "properties",
	"placementId":   "placement_id",
	"impressionId":  "impression_id",
	"modelVersion":  "model_version",
	"currency":      "currency",
	"value":         "value",
	"price":         "price",
	"quantity":      "quantity",
	"transactionId": "transaction_id",
	"coupon":        "coupon",
	"itemCategory":  "item_category",
	"itemListId":    "item_list_id",
	"itemListName":  "item_list_name",
	"eventGroupId":  "event_group_id",
	"shippingTier":  "shipping_tier",
	"paymentType":   "payment_type",
	"gaClientId":    "ga_client_id",
}

func eventText(t *testing.T, ev *analyticsv1.TrackingEvent, name protoreflect.Name) string {
	t.Helper()
	m := ev.ProtoReflect()
	field := m.Descriptor().Fields().ByName(name)
	if field == nil {
		t.Fatalf("TrackingEvent has no field %s", name)
	}
	if !field.IsMap() {
		return m.Get(field).String()
	}
	entries := map[string]any{}
	m.Get(field).Map().Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		entries[k.String()] = v.String()
		return true
	})
	return fmt.Sprint(entries)
}

func TestTrackAcceptsEveryBrowserBeaconWithEveryField(t *testing.T) {
	body, err := os.ReadFile("../../../../packages/web/analytics/testdata/beacons.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	var beacons []map[string]any
	if err := dec.Decode(&beacons); err != nil {
		t.Fatal(err)
	}

	pub := &tapePublisher{t: t}
	req := tapeRequest(string(body))
	req.Header.Set("Cookie", "agora_consent=v=1&a=1&m=0&p=1&ts=1760000000")
	rec, _ := runTape(t, pub, req)
	if want := fmt.Sprintf("{\"accepted\":%d,\"dropped\":0}\n", len(beacons)); rec.Code != http.StatusAccepted || rec.Body.String() != want {
		t.Fatalf("answer = %d %q, want %q", rec.Code, rec.Body.String(), want)
	}

	types := map[string]bool{}
	ids := map[string]bool{"": true}
	for i, beacon := range beacons {
		call := pub.calls[i]
		name := fmt.Sprint(beacon["type"])
		types[name] = true
		if got, want := call.ev.GetEventType().String(), "EVENT_TYPE_"+strings.ToUpper(name); got != want {
			t.Errorf("beacon %d: event type = %s, want %s", i, got, want)
		}
		if ids[call.eventID] {
			t.Errorf("beacon %d: event id %q is empty or used twice", i, call.eventID)
		}
		ids[call.eventID] = true
		for key, value := range beacon {
			if key == "type" || key == "eventId" {
				continue
			}
			field, known := wireFields[key]
			if !known {
				t.Errorf("beacon %d: the gateway test does not know the field %s", i, key)
				continue
			}
			if got, want := eventText(t, call.ev, field), fmt.Sprint(value); got != want {
				t.Errorf("beacon %d: %s = %q, want the %s of the beacon %q", i, field, got, key, want)
			}
		}
	}
	for name := range beaconEventTypes {
		canonical := strings.ToLower(strings.TrimPrefix(beaconEventTypes[name].String(), "EVENT_TYPE_"))
		if !types[canonical] {
			t.Errorf("no browser beacon of type %s", canonical)
		}
	}
}
