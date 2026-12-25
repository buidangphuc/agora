package chatfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const within = 20 * time.Second

type hint struct{ room, event, data string }

type rooms struct {
	mu    sync.Mutex
	hints []hint
}

func (r *rooms) Broadcast(room, event string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hints = append(r.hints, hint{room, event, string(b)})
}

func (r *rooms) all() []hint {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.hints)
}

func (r *rooms) got(id string) bool {
	return slices.Contains(r.all(), messageHint(id))
}

func messageHint(id string) hint {
	return hint{"chat:t1", "chat.message", fmt.Sprintf(`{"message_id":%q}`, id)}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func event(t *testing.T, typ string, msg *chatv1.ChatMessage) []byte {
	t.Helper()
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e1", Type: typ, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func message(t *testing.T, id string) []byte {
	t.Helper()
	return event(t, chatMessageType, &chatv1.ChatMessage{Id: id, ThreadId: "t1", SenderId: "seller-1", RecipientId: "buyer-1", Content: "secret text"})
}

func newFeed(t *testing.T, brokers, topic string, r Broadcaster, logger *slog.Logger) *Feed {
	t.Helper()
	f, err := New(sdkconfig.Kafka{Brokers: brokers}, topic, r, logger)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func start(t *testing.T, f *Feed) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run = %v, want nil", err)
			}
		case <-time.After(15 * time.Second):
			t.Error("Run did not stop after its context was cancelled")
		}
	})
}

func produceUntilHeard(t *testing.T, brokers, topic, prefix string, rs ...*rooms) {
	t.Helper()
	n := 0
	testkit.Eventually(t, within, func() bool {
		n++
		testkit.Produce(t, brokers, topic, "t1", message(t, fmt.Sprintf("%s-%d", prefix, n)))
		time.Sleep(200 * time.Millisecond)
		for _, r := range rs {
			if len(r.all()) == 0 {
				return false
			}
		}
		return true
	})
}

func TestHintHoldsOnlyTheMessageID(t *testing.T) {
	raw, err := os.ReadFile("../../../../contexts/messaging/chat/internal/events/testdata/chat_message_event.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct{ Envelope, Payload json.RawMessage }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	envelope, msg := &eventsv1.EventEnvelope{}, &chatv1.ChatMessage{}
	if err := protojson.Unmarshal(golden.Envelope, envelope); err != nil {
		t.Fatal(err)
	}
	if err := protojson.Unmarshal(golden.Payload, msg); err != nil {
		t.Fatal(err)
	}
	if envelope.Payload, err = proto.Marshal(msg); err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}

	r := &rooms{}
	if err := apply(r, value); err != nil {
		t.Fatal(err)
	}
	if want := []hint{{"chat:t1", "chat.message", `{"message_id":"m1"}`}}; !reflect.DeepEqual(r.all(), want) {
		t.Fatalf("hints = %v, want %v", r.all(), want)
	}
}

func TestOtherTypesAndMissingIDsAreNotBroadcast(t *testing.T) {
	r := &rooms{}
	if err := apply(r, event(t, "platform.chat.v1.Other", &chatv1.ChatMessage{Id: "m1", ThreadId: "t1"})); err != nil {
		t.Errorf("another event type = %v, want it ignored", err)
	}
	for name, msg := range map[string]*chatv1.ChatMessage{
		"no thread id": {Id: "m1"},
		"no id":        {ThreadId: "t1"},
	} {
		if err := apply(r, event(t, chatMessageType, msg)); err == nil {
			t.Errorf("%s: no error, want a bad record", name)
		}
	}
	if len(r.all()) != 0 {
		t.Errorf("hints = %v, want none", r.all())
	}
}

func TestEveryReplicaDeliversTheMessage(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "chat.events.replicas"
	testkit.Produce(t, brokers, topic, "t1", message(t, "old"))
	first, second := &rooms{}, &rooms{}
	start(t, newFeed(t, brokers, topic, first, nil))
	start(t, newFeed(t, brokers, topic, second, nil))
	produceUntilHeard(t, brokers, topic, "warm", first, second)

	testkit.Produce(t, brokers, topic, "t1", message(t, "m-both"))
	testkit.Eventually(t, within, func() bool { return first.got("m-both") && second.got("m-both") })
}

func TestOldMessagesAreNotReplayedAtStart(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "chat.events.old"
	testkit.Produce(t, brokers, topic, "t1", message(t, "old"))
	r := &rooms{}
	start(t, newFeed(t, brokers, topic, r, nil))
	produceUntilHeard(t, brokers, topic, "new", r)
	if r.got("old") {
		t.Fatal("a message from before the start was delivered")
	}
}

func TestFeedCreatesNoConsumerGroup(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "chat.events.nogroup"
	testkit.Produce(t, brokers, topic, "t1", message(t, "old"))
	r := &rooms{}
	start(t, newFeed(t, brokers, topic, r, nil))
	produceUntilHeard(t, brokers, topic, "new", r)

	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	resp, err := kmsg.NewPtrListGroupsRequest().RequestWith(context.Background(), cl)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Groups) != 0 {
		t.Fatalf("the broker lists the groups %+v, want none", resp.Groups)
	}
}

func TestUndecodableRecordIsSkippedAndCounted(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "chat.events.bad"
	testkit.Produce(t, brokers, topic, "t1", message(t, "old"))
	logs := &syncBuf{}
	r := &rooms{}
	f := newFeed(t, brokers, topic, r, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	start(t, f)
	produceUntilHeard(t, brokers, topic, "warm", r)

	testkit.Produce(t, brokers, topic, "user-42", []byte{0xff, 0xff, 0xff})
	testkit.Produce(t, brokers, topic, "t1", message(t, "after"))
	testkit.Eventually(t, within, func() bool { return r.got("after") })

	if got := f.Stats().Skipped; got != 1 {
		t.Errorf("skipped = %d, want 1", got)
	}
	out := logs.String()
	for _, private := range []string{"user-42", "seller-1", "buyer-1", "secret text"} {
		if strings.Contains(out, private) {
			t.Errorf("the log holds %q:\n%s", private, out)
		}
	}
	if !strings.Contains(out, "partition=0") || !strings.Contains(out, "offset=") {
		t.Errorf("no line names the partition and the offset:\n%s", out)
	}
}

func metricValue(t *testing.T, r *sdkmetric.ManualReader, name string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := r.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			switch d := m.Data.(type) {
			case metricdata.Gauge[int64]:
				return d.DataPoints[0].Value
			case metricdata.Sum[int64]:
				return d.DataPoints[0].Value
			}
		}
	}
	t.Fatalf("%s is not reported", name)
	return 0
}

func TestGaugesFollowTheBroker(t *testing.T) {
	broker := testkit.RestartableRedpanda(t)
	const topic = "chat.events.gauges"
	testkit.Produce(t, broker.Brokers, topic, "t1", message(t, "old"))

	prev := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(prev) })

	f := newFeed(t, broker.Brokers, topic, &rooms{}, nil)
	if err := RegisterMetrics(f); err != nil {
		t.Fatal(err)
	}
	if got := metricValue(t, reader, "gateway_chat_feed_up"); got != 0 {
		t.Fatalf("up before Run = %d, want 0", got)
	}
	start(t, f)
	testkit.Eventually(t, within, func() bool { return metricValue(t, reader, "gateway_chat_feed_up") == 1 })
	if lag, skipped := metricValue(t, reader, "gateway_chat_feed_lag"), metricValue(t, reader, "gateway_chat_feed_skipped"); lag != 0 || skipped != 0 {
		t.Fatalf("lag = %d, skipped = %d, want 0 and 0", lag, skipped)
	}

	broker.Stop(t)
	testkit.Eventually(t, 15*time.Second, func() bool { return metricValue(t, reader, "gateway_chat_feed_up") == 0 })
}
