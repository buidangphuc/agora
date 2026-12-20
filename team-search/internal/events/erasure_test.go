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

	eventsv1 "github.com/buidangphuc/team-search/generated/platform/events/v1"
	identityv1 "github.com/buidangphuc/team-search/generated/platform/identity/v1"
	"github.com/buidangphuc/team-search/internal/events"
)

const (
	userErasedType        = "platform.identity.v1.UserErased"
	userStatusChangedType = "platform.identity.v1.UserStatusChanged"
	identityTopic         = "identity.events"
	erasedUser            = "user-0a1b2c3d-raw-id"
)

type fakeEraser struct {
	mu    sync.Mutex
	rows  map[string]int64
	calls []string
	err   error
}

func newFakeEraser(rows map[string]int64) *fakeEraser { return &fakeEraser{rows: rows} }

func (f *fakeEraser) DeleteByUser(_ context.Context, userID string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, userID)
	if f.err != nil {
		return 0, f.err
	}
	n := f.rows[userID]
	delete(f.rows, userID)
	return n, nil
}

func (f *fakeEraser) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type syncBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func erasureHandler(t *testing.T, st events.UserEraser) (consume.Handler, *syncBuf, *kafkax.Fingerprinter) {
	t.Helper()
	fp, err := kafkax.NewFingerprinter("erasure-test-fp-secret")
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncBuf{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return events.NewErasureHandler(st, identityTopic, fp, logger), logs, fp
}

func erasureEnvelope(t *testing.T, typ string, payload proto.Message) []byte {
	t.Helper()
	p, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	b, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "evt-erase-1", Type: typ, Payload: p, OccurredAt: timestamppb.New(time.Unix(1700000000, 0)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func erasedRecord(t *testing.T, userID string) consume.Record {
	t.Helper()
	return consume.Record{
		Topic: identityTopic, Key: []byte(userID),
		Value: erasureEnvelope(t, userErasedType, &identityv1.UserErased{UserId: userID, Roles: []string{"buyer"}}),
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

// Scenario: A user with no saved searches is a no-op.
func TestErasureUnknownUserIsNoOp(t *testing.T) {
	st := newFakeEraser(map[string]int64{"someone-else": 2})
	h, _, _ := erasureHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatalf("handler error for a user with no rows: %v", err)
	}
	if st.rows["someone-else"] != 2 {
		t.Error("another user's rows changed")
	}
}

// Scenario: A replayed event changes nothing.
func TestErasureReplayIsIdempotent(t *testing.T) {
	st := newFakeEraser(map[string]int64{erasedUser: 3})
	h, _, _ := erasureHandler(t, st)
	rec := erasedRecord(t, erasedUser)
	for i := 0; i < 2; i++ {
		if err := h(context.Background(), rec); err != nil {
			t.Fatalf("delivery %d: %v", i+1, err)
		}
	}
	if _, left := st.rows[erasedUser]; left {
		t.Error("rows of the user remain")
	}
	if st.callCount() != 2 {
		t.Errorf("delete calls = %d, want 2", st.callCount())
	}
}

// Scenario: Other identity events and other topics are ignored.
func TestErasureIgnoresOtherEventTypes(t *testing.T) {
	st := newFakeEraser(map[string]int64{erasedUser: 3})
	h, _, _ := erasureHandler(t, st)

	other := consume.Record{
		Topic: identityTopic, Key: []byte(erasedUser),
		Value: erasureEnvelope(t, userStatusChangedType, &identityv1.UserStatusChanged{UserId: erasedUser}),
	}
	if err := h(context.Background(), other); err != nil {
		t.Fatalf("UserStatusChanged: %v", err)
	}
	wrongTopic := erasedRecord(t, erasedUser)
	wrongTopic.Topic = "listing.events"
	if err := h(context.Background(), wrongTopic); err != nil {
		t.Fatalf("UserErased on another topic: %v", err)
	}
	if st.callCount() != 0 || st.rows[erasedUser] != 3 {
		t.Errorf("a record that is not UserErased on %s deleted rows (calls=%d)", identityTopic, st.callCount())
	}
}

// Scenario: A malformed event goes to the DLQ without retry.
func TestErasureMalformedEventIsPermanent(t *testing.T) {
	cases := map[string][]byte{
		"not an envelope": {0xff, 0xff, 0xff},
		"undecodable payload": func() []byte {
			b, _ := proto.Marshal(&eventsv1.EventEnvelope{Type: userErasedType, Payload: []byte{0xff, 0xff}})
			return b
		}(),
		"empty user id": erasureEnvelope(t, userErasedType, &identityv1.UserErased{}),
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			st := newFakeEraser(map[string]int64{erasedUser: 3})
			h, _, _ := erasureHandler(t, st)
			err := h(context.Background(), consume.Record{Topic: identityTopic, Value: value})
			if err == nil || !isPermanent(err) {
				t.Fatalf("err = %v, want a consume.Permanent error", err)
			}
			if st.callCount() != 0 {
				t.Errorf("a malformed event reached the store %d times", st.callCount())
			}
		})
	}
}

// Scenario: A store failure rolls back and is retried (handler level: the error is not permanent).
func TestErasureStoreFailureIsReturnedPlain(t *testing.T) {
	st := newFakeEraser(map[string]int64{erasedUser: 3})
	st.err = errors.New("postgres unavailable")
	h, _, _ := erasureHandler(t, st)
	err := h(context.Background(), erasedRecord(t, erasedUser))
	if err == nil || isPermanent(err) {
		t.Fatalf("err = %v, want a plain error so consume retries", err)
	}
}

// Scenario: The erased id is not logged.
func TestErasureLogsNoRawUserID(t *testing.T) {
	st := newFakeEraser(map[string]int64{erasedUser: 3})
	h, logs, fp := erasureHandler(t, st)
	if err := h(context.Background(), erasedRecord(t, erasedUser)); err != nil {
		t.Fatal(err)
	}
	out := logs.String()
	if strings.Contains(out, erasedUser) {
		t.Errorf("a log line contains the raw user id:\n%s", out)
	}
	if want := fp.Of([]byte(erasedUser)); !strings.Contains(out, want) {
		t.Errorf("log does not carry the fingerprint %s:\n%s", want, out)
	}
	if !strings.Contains(out, `"rows":3`) {
		t.Errorf("log does not carry the deleted row count:\n%s", out)
	}
}
