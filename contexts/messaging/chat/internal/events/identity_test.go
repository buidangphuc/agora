package events_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	userErasedType        = "platform.identity.v1.UserErased"
	userStatusChangedType = "platform.identity.v1.UserStatusChanged"
	erasedUser            = "user-0a1b2c3d-raw-id"
	erasureSecret         = "chat-test-secret"
)

var erasureT0 = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

type fakeEraser struct {
	mu     sync.Mutex
	erased []string
	n      int
	err    error
}

func (f *fakeEraser) Erase(_ context.Context, userID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	if f.err != nil {
		return 0, f.err
	}
	f.erased = append(f.erased, userID)
	return 7, nil
}

func (f *fakeEraser) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func (f *fakeEraser) ids() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.erased...)
}

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func identityHandler(t *testing.T, st *fakeEraser) (consume.Handler, *logBuffer, *kafkax.Fingerprinter) {
	t.Helper()
	fp, err := kafkax.NewFingerprinter(erasureSecret)
	if err != nil {
		t.Fatal(err)
	}
	logs := &logBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return events.IdentityEventHandler(st, fp, logger), logs, fp
}

func identityEnvelope(t *testing.T, eventID, typ string, msg proto.Message) []byte {
	t.Helper()
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: eventID, Type: typ, OccurredAt: timestamppb.New(erasureT0), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func erasedRecord(t *testing.T, userID string) consume.Record {
	t.Helper()
	return consume.Record{
		Topic: "identity.events", Key: []byte(userID),
		Value: identityEnvelope(t, "evt-erase-1", userErasedType, &identityv1.UserErased{
			UserId: userID, Roles: []string{"buyer", "seller"}, ErasedAt: timestamppb.New(erasureT0),
		}),
	}
}

func isPermanent(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if fmt.Sprintf("%T", e) == "consume.permanentError" {
			return true
		}
	}
	return false
}

// Scenario: The user's messages are replaced and the thread is kept (handler passes the user id to the store)
func TestIdentityUserErasedCallsStoreWithUserID(t *testing.T) {
	st := &fakeEraser{}
	h, _, _ := identityHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if got := st.ids(); len(got) != 1 || got[0] != erasedUser {
		t.Fatalf("store erased %v, want [%s]", got, erasedUser)
	}
}

// Scenario: Message text and the erased id are not logged
func TestIdentityErasureLogsNoRawUserIDOrText(t *testing.T) {
	st := &fakeEraser{}
	h, logs, fp := identityHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatalf("handler: %v", err)
	}
	out := logs.String()
	if strings.TrimSpace(out) == "" {
		t.Fatal("handler logged nothing; a count and a hashed id are required")
	}
	if strings.Contains(out, erasedUser) {
		t.Fatalf("raw user id leaked in log: %s", out)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("log line is not JSON: %v", err)
		}
		for key := range rec {
			if !slices.Contains([]string{"time", "level", "msg", "rows", "user_fp"}, key) {
				t.Fatalf("unexpected log attribute %q: %s", key, out)
			}
		}
	}
	if !strings.Contains(out, fp.Of([]byte(erasedUser))) {
		t.Fatalf("log lacks the hashed id %s: %s", fp.Of([]byte(erasedUser)), out)
	}
}

// Scenario: Message text and the erased id are not logged (also on store failure)
func TestIdentityErasureStoreFailureLogsNoRawUserIDAndIsRetryable(t *testing.T) {
	st := &fakeEraser{err: errors.New("database unavailable")}
	h, logs, _ := identityHandler(t, st)
	err := h(context.Background(), erasedRecord(t, erasedUser))
	if err == nil || isPermanent(err) {
		t.Fatalf("store failure must be returned as retryable, got %v", err)
	}
	if strings.Contains(logs.String(), erasedUser) {
		t.Fatalf("raw user id leaked in log: %s", logs.String())
	}
}

// Scenario: A malformed event goes to the DLQ
func TestIdentityMalformedEnvelopeIsPermanent(t *testing.T) {
	st := &fakeEraser{}
	h, _, _ := identityHandler(t, st)
	err := h(context.Background(), consume.Record{Topic: "identity.events", Key: []byte("k"), Value: []byte("not a proto \xff\xff")})
	if err == nil || !isPermanent(err) {
		t.Fatalf("malformed envelope must be a permanent error, got %v", err)
	}
	if len(st.ids()) != 0 {
		t.Fatal("store was called for a malformed record")
	}
}

// Scenario: A malformed event goes to the DLQ (undecodable UserErased payload)
func TestIdentityMalformedUserErasedPayloadIsPermanent(t *testing.T) {
	st := &fakeEraser{}
	h, _, _ := identityHandler(t, st)
	env, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-bad", Type: userErasedType, OccurredAt: timestamppb.New(erasureT0), Payload: []byte("\xff\xff\xff")})
	if err != nil {
		t.Fatal(err)
	}
	err = h(context.Background(), consume.Record{Topic: "identity.events", Value: env})
	if err == nil || !isPermanent(err) {
		t.Fatalf("undecodable payload must be permanent, got %v", err)
	}
	if len(st.ids()) != 0 {
		t.Fatal("store was called for a malformed record")
	}
}

// Scenario: A malformed event goes to the DLQ (empty user_id)
func TestIdentityEmptyUserIDIsPermanentAndErasesNothing(t *testing.T) {
	st := &fakeEraser{}
	h, _, _ := identityHandler(t, st)
	err := h(context.Background(), erasedRecord(t, ""))
	if err == nil || !isPermanent(err) {
		t.Fatalf("empty user_id must be a permanent error, got %v", err)
	}
	if len(st.ids()) != 0 {
		t.Fatalf("store erased %v for an empty user id", st.ids())
	}
}

// Scenario: Other identity events are ignored
func TestIdentityIgnoresOtherEventTypes(t *testing.T) {
	st := &fakeEraser{}
	h, _, _ := identityHandler(t, st)
	rec := consume.Record{Topic: "identity.events", Key: []byte(erasedUser), Value: identityEnvelope(t, "evt-2", userStatusChangedType,
		&identityv1.UserStatusChanged{UserId: erasedUser, ChangedAt: timestamppb.New(erasureT0)})}
	if err := h(context.Background(), rec); err != nil {
		t.Fatalf("other event types must be ignored without error, got %v", err)
	}
	if len(st.ids()) != 0 {
		t.Fatalf("store erased %v for UserStatusChanged", st.ids())
	}
}

// Scenario: A replayed event changes nothing (each delivery returns no error)
func TestIdentityReplayedUserErasedReturnsNoError(t *testing.T) {
	st := &fakeEraser{}
	h, _, _ := identityHandler(t, st)
	for i := 0; i < 2; i++ {
		if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
			t.Fatalf("delivery %d: %v", i+1, err)
		}
	}
}

func TestIdentityTransientStoreFailureIsDeadLetteredWithinTheRetryBudget(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "identity.events"
	testkit.Produce(t, brokers, topic, erasedUser, identityEnvelope(t, "evt-erase-transient", userErasedType, &identityv1.UserErased{
		UserId: erasedUser, ErasedAt: timestamppb.New(erasureT0),
	}))

	fp, err := kafkax.NewFingerprinter(erasureSecret)
	if err != nil {
		t.Fatal(err)
	}
	st := &fakeEraser{err: errors.New("store unavailable")}
	dlq := testkit.NewRecorder()
	client, err := events.NewIdentityClient(config.Kafka{Brokers: brokers}, "chat.erasure-budget-test", topic)
	if err != nil {
		t.Fatalf("consumer client: %v", err)
	}
	logger := slog.New(slog.NewJSONHandler(&logBuffer{}, nil))
	c, err := events.NewIdentityConsumer(client, st, dlq, topic, fp, logger, events.WithRetryBudget(300*time.Millisecond))
	if err != nil {
		t.Fatalf("consumer: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("consumer did not stop")
		}
		client.Close()
	})

	testkit.Eventually(t, 30*time.Second, func() bool { return len(dlq.Records()) == 1 })
	recs := dlq.Records()
	if recs[0].Topic != topic+".chat.dlq" {
		t.Errorf("dlq topic = %q, want %q", recs[0].Topic, topic+".chat.dlq")
	}
	if got := st.calls(); got < 2 {
		t.Errorf("store attempts = %d, want at least 2 before the record is dead-lettered", got)
	}
	if got := st.ids(); len(got) != 0 {
		t.Errorf("store erased %v, want nothing while it fails", got)
	}
}
