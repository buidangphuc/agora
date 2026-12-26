package events_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/ga4relay"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type flakyMappings struct {
	ga4relay.MappingStore
	failures int
	calls    int
}

func (f *flakyMappings) Erase(ctx context.Context, buyerID string) error {
	f.calls++
	if f.calls <= f.failures {
		return errors.New("duckdb: database is read-only")
	}
	return f.MappingStore.Erase(ctx, buyerID)
}

func relayMappings(t *testing.T) (ga4relay.MappingStore, func(string) int) {
	t.Helper()
	w := erWriter(t)
	store, err := ga4relay.NewSQLMappingStore(context.Background(), w.DB(), time.Now, "test-secret")
	require.NoError(t, err)
	require.NoError(t, store.Put(context.Background(), "buyer-erase", "111.1"))
	require.NoError(t, store.Put(context.Background(), "buyer-keep", "222.2"))
	return store, func(buyer string) int {
		return erCount(t, w, `SELECT count(*) FROM ga4_relay_client_map WHERE buyer_id = ?`, buyer)
	}
}

func relayErasureHandler(t *testing.T, store ga4relay.MappingStore) (consume.Handler, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	fp, err := kafkax.NewFingerprinter("fp-secret")
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return events.NewErasureHandler(ga4relay.NewMappingEraser(store), fp, logger), buf
}

// Scenario: AUE-41 UserErased deletes the relay mapping
func TestRelayErasureDeletesClientMapRow(t *testing.T) {
	store, rows := relayMappings(t)
	h, _ := relayErasureHandler(t, store)

	require.NoError(t, h(context.Background(), erUserErased(t, "buyer-erase")))

	assert.Zero(t, rows("buyer-erase"))
	assert.Equal(t, 1, rows("buyer-keep"))
	_, ok, err := store.Get(context.Background(), "buyer-erase")
	require.NoError(t, err)
	assert.False(t, ok)
	id, ok, err := store.Get(context.Background(), "buyer-keep")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "222.2", id)
}

func TestTheErasureThatIdentityProducesDeletesTheMappingOfThatUser(t *testing.T) {
	store, rows := relayMappings(t)
	require.NoError(t, store.Put(context.Background(), "user-1", "333.3"))
	h, _ := relayErasureHandler(t, store)
	value := testkit.GoldenEvent(t, "../../../../identity/identity/internal/identity/testdata/user_erased.golden.json",
		&eventsv1.EventEnvelope{}, &identityv1.UserErased{})

	require.NoError(t, h(context.Background(), consume.Record{Value: value}))

	assert.Zero(t, rows("user-1"))
	assert.Equal(t, 1, rows("buyer-keep"))
}

// Scenario: AUE-42 A replayed UserErased changes nothing
func TestRelayErasureReplayIsNoOp(t *testing.T) {
	store, rows := relayMappings(t)
	h, _ := relayErasureHandler(t, store)
	rec := erUserErased(t, "buyer-erase")

	require.NoError(t, h(context.Background(), rec))
	require.NoError(t, h(context.Background(), rec))

	assert.Zero(t, rows("buyer-erase"))
	assert.Equal(t, 1, rows("buyer-keep"))
}

// Scenario: AUE-43 Poison records go to the relay erasure DLQ
func TestRelayErasureParksMalformed(t *testing.T) {
	store, rows := relayMappings(t)
	h, _ := relayErasureHandler(t, store)

	for name, rec := range map[string]consume.Record{
		"not an envelope": {Key: []byte("k"), Value: []byte("\xff\xff\xff\xff not protobuf")},
		"empty user id":   erUserErased(t, ""),
	} {
		t.Run(name, func(t *testing.T) {
			err := h(context.Background(), rec)
			require.Error(t, err)
			assert.ErrorIs(t, err, events.ErrDeadLetter)
		})
	}
	assert.Equal(t, 1, rows("buyer-erase"))
	assert.Equal(t, 1, rows("buyer-keep"))
}

// Scenario: AUE-44 A failed delete is retried and commits nothing
func TestRelayErasureFailureRetriesWithoutCommit(t *testing.T) {
	store, rows := relayMappings(t)
	flaky := &flakyMappings{MappingStore: store, failures: 1}
	h, _ := relayErasureHandler(t, flaky)
	rec := erUserErased(t, "buyer-erase")

	err := h(context.Background(), rec)

	require.Error(t, err)
	assert.NotErrorIs(t, err, events.ErrDeadLetter)
	assert.Equal(t, 1, rows("buyer-erase"))

	require.NoError(t, h(context.Background(), rec))
	assert.Zero(t, rows("buyer-erase"))
}

// Scenario: AUE-45 Another event type is skipped
func TestRelayErasureSkipsOtherTypes(t *testing.T) {
	store, rows := relayMappings(t)
	h, _ := relayErasureHandler(t, store)
	rec := consume.Record{Key: []byte("buyer-erase"), Value: erEnvelope(t, "evt-status", "platform.identity.v1.UserStatusChanged",
		&identityv1.UserStatusChanged{UserId: "buyer-erase", ChangedAt: timestamppb.New(erAt)})}

	require.NoError(t, h(context.Background(), rec))

	assert.Equal(t, 1, rows("buyer-erase"))
	assert.Equal(t, 1, rows("buyer-keep"))
	b, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "e", Type: "platform.identity.v1.UserRegistered"})
	require.NoError(t, err)
	require.NoError(t, h(context.Background(), consume.Record{Key: []byte("k"), Value: b}))
}

// Scenario: AUE-46 The erased id is not logged
func TestRelayErasureLogsNoRawUserID(t *testing.T) {
	store, _ := relayMappings(t)
	flaky := &flakyMappings{MappingStore: store, failures: 1}
	h, buf := relayErasureHandler(t, flaky)
	rec := erUserErased(t, "buyer-erase")

	require.Error(t, h(context.Background(), rec))
	require.NoError(t, h(context.Background(), rec))
	poison := erUserErased(t, "")
	poison.Key = []byte("buyer-erase")
	_ = h(context.Background(), poison)

	assert.NotContains(t, buf.String(), "buyer-erase")
}
