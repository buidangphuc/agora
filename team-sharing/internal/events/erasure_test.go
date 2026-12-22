package events_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
	eventsv1 "github.com/buidangphuc/team-sharing/generated/platform/events/v1"
	identityv1 "github.com/buidangphuc/team-sharing/generated/platform/identity/v1"
	"github.com/buidangphuc/team-sharing/internal/events"
)

const (
	userErasedType        = "platform.identity.v1.UserErased"
	userStatusChangedType = "platform.identity.v1.UserStatusChanged"
	erasedUser            = "user-0a1b2c3d-raw-id"
	erasureSecret         = "sharing-test-secret"
)

var erasureT0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type fakeBlanker struct {
	mu      sync.Mutex
	owners  map[string]int64
	calls   []string
	failing error
}

func newFakeBlanker(owners map[string]int64) *fakeBlanker { return &fakeBlanker{owners: owners} }

func (f *fakeBlanker) BlankCreator(_ context.Context, userID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, userID)
	if f.failing != nil {
		return 0, f.failing
	}
	if userID == "" || userID == "anonymous" {
		return 0, nil
	}
	n := f.owners[userID]
	f.owners[userID] = 0
	return n, nil
}

func (f *fakeBlanker) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeBlanker) setFailing(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failing = err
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

func newHandler(t *testing.T, st events.CreatorBlanker) (consume.Handler, *logBuffer, *kafkax.Fingerprinter) {
	t.Helper()
	fp, err := kafkax.NewFingerprinter(erasureSecret)
	if err != nil {
		t.Fatal(err)
	}
	logs := &logBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return events.IdentityEventHandler(st, fp, logger), logs, fp
}

func envelope(t *testing.T, typ string, msg proto.Message) []byte {
	t.Helper()
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-1", Type: typ, OccurredAt: timestamppb.New(erasureT0), Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func erasedRecord(t *testing.T, userID string) consume.Record {
	t.Helper()
	return consume.Record{Topic: "identity.events", Key: []byte(userID), Value: envelope(t, userErasedType, &identityv1.UserErased{
		UserId: userID, Roles: []string{"seller"}, ErasedAt: timestamppb.New(erasureT0),
	})}
}

func isPermanent(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if fmt.Sprintf("%T", e) == "consume.permanentError" {
			return true
		}
	}
	return false
}

func TestErasureUnknownUserIsNoOp(t *testing.T) {
	st := newFakeBlanker(map[string]int64{})
	h, _, _ := newHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if got := st.seen(); len(got) != 1 || got[0] != erasedUser {
		t.Fatalf("store calls = %v", got)
	}
}

func TestErasureReplayIsIdempotent(t *testing.T) {
	st := newFakeBlanker(map[string]int64{erasedUser: 3})
	h, _, _ := newHandler(t, st)
	for i := 0; i < 2; i++ {
		if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
			t.Fatalf("delivery %d: %v", i+1, err)
		}
	}
	if st.owners[erasedUser] != 0 {
		t.Fatalf("links left: %d", st.owners[erasedUser])
	}
}

func TestErasureStoreFailureIsRetried(t *testing.T) {
	st := newFakeBlanker(map[string]int64{erasedUser: 2})
	st.setFailing(errors.New("database unavailable"))
	h, _, _ := newHandler(t, st)
	err := h(context.Background(), erasedRecord(t, erasedUser))
	if err == nil || isPermanent(err) {
		t.Fatalf("store failure must be retryable, got %v", err)
	}
	st.setFailing(nil)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	if st.owners[erasedUser] != 0 {
		t.Fatal("redelivery did not blank the creator")
	}
}

func TestErasureNeverTouchesAnonymousLinks(t *testing.T) {
	st := newFakeBlanker(map[string]int64{"": 4, "anonymous": 4})
	h, _, _ := newHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, "anonymous")); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if st.owners[""] != 4 || st.owners["anonymous"] != 4 {
		t.Fatalf("anonymous links changed: %v", st.owners)
	}
}

func TestErasureMalformedEventIsPermanent(t *testing.T) {
	st := newFakeBlanker(map[string]int64{erasedUser: 1})
	h, _, _ := newHandler(t, st)
	bad := consume.Record{Topic: "identity.events", Value: []byte("not a proto \xff\xff")}
	if err := h(context.Background(), bad); err == nil || !isPermanent(err) {
		t.Fatalf("undecodable envelope must be permanent, got %v", err)
	}
	badPayload, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e", Type: userErasedType, Payload: []byte("\xff\xff\xff")})
	if err != nil {
		t.Fatal(err)
	}
	if err := h(context.Background(), consume.Record{Topic: "identity.events", Value: badPayload}); err == nil || !isPermanent(err) {
		t.Fatalf("undecodable payload must be permanent, got %v", err)
	}
	if err := h(context.Background(), erasedRecord(t, "")); err == nil || !isPermanent(err) {
		t.Fatalf("empty user id must be permanent, got %v", err)
	}
	if got := st.seen(); len(got) != 0 {
		t.Fatalf("store called for poison records: %v", got)
	}
}

func TestErasureIgnoresOtherEventTypes(t *testing.T) {
	st := newFakeBlanker(map[string]int64{erasedUser: 1})
	h, _, _ := newHandler(t, st)
	rec := consume.Record{Topic: "identity.events", Value: envelope(t, userStatusChangedType, &identityv1.UserStatusChanged{UserId: erasedUser, ChangedAt: timestamppb.New(erasureT0)})}
	if err := h(context.Background(), rec); err != nil {
		t.Fatalf("other types must be ignored, got %v", err)
	}
	if got := st.seen(); len(got) != 0 {
		t.Fatalf("store called for UserStatusChanged: %v", got)
	}
}

func TestErasureLogsNoRawUserID(t *testing.T) {
	st := newFakeBlanker(map[string]int64{erasedUser: 1})
	h, logs, fp := newHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatalf("handler: %v", err)
	}
	st.setFailing(errors.New("database unavailable"))
	_ = h(context.Background(), erasedRecord(t, erasedUser))
	out := logs.String()
	if strings.TrimSpace(out) == "" {
		t.Fatal("handler logged nothing; a count and a fingerprint are required")
	}
	if strings.Contains(out, erasedUser) {
		t.Fatalf("raw user id leaked in log: %s", out)
	}
	if !strings.Contains(out, fp.Of([]byte(erasedUser))) {
		t.Fatalf("log lacks the fingerprint: %s", out)
	}
}
