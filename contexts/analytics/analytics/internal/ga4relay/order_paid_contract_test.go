package ga4relay

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestThePaidOrderThatOrderProducesIsSentOnceWithoutPersonalData(t *testing.T) {
	var bodies, queryKeys, raw []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		raw = append(raw, r.URL.String()+" "+string(b))
		for k := range r.URL.Query() {
			queryKeys = append(queryKeys, k)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	g := newRig(t)
	if err := NewMappingHandler(g.maps).Handle(context.Background(), trackingRec(t, "buyer-1", "user", "123.4", true)); err != nil {
		t.Fatal(err)
	}
	g.r = NewRelay(RelayConfig{
		Mappings: g.maps, Ledger: g.ledger, Now: g.clk.Now, Logger: slog.New(slog.DiscardHandler), KeyFP: g.fp,
		Sender: NewClient(ClientConfig{Endpoint: srv.URL + "/mp/collect", MeasurementID: "G-TEST", APISecret: "s3cret"}),
	})
	value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/order_paid.golden.json", &eventsv1.EventEnvelope{}, &orderv1.OrderPaidEvent{})
	for range 2 {
		g.handle(t, consume.Record{Topic: "order.events", Key: []byte("order-1"), Value: value})
	}

	if len(bodies) != 1 {
		t.Fatalf("requests = %d, want 1", len(bodies))
	}
	b := decode(t, []byte(bodies[0]))
	if b.ClientID != "123.4" || len(b.Events) != 1 || b.Events[0].Name != "purchase" {
		t.Fatalf("body = %s, want one purchase of client 123.4", bodies[0])
	}
	p := b.Events[0].Params
	if p.TransactionID != "order-1" || p.Currency != "VND" || p.Value != 300000 || len(p.Items) != 2 ||
		p.Items[0].ItemID != "listing-1:variant-1" || p.Items[0].Quantity != 2 || p.Items[0].Price != 100000 ||
		p.Items[1].ItemID != "listing-2" || p.Items[1].Quantity != 1 || p.Items[1].Price != 100000 {
		t.Fatalf("params = %+v, want the order that the event carries", p)
	}
	for _, personal := range []string{"buyer_id", "user_id", "email", "phone", "buyer-1"} {
		if strings.Contains(strings.ToLower(raw[0]), personal) {
			t.Errorf("the request holds %q: %s", personal, raw[0])
		}
	}
	slices.Sort(queryKeys)
	if !slices.Equal(queryKeys, []string{"api_secret", "measurement_id"}) {
		t.Errorf("query keys = %v, want api_secret and measurement_id only", queryKeys)
	}
}
