package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestErasureConsumerPassesNoRecordWhileItsDLQTopicIsMissing(t *testing.T) {
	brokers := testkit.Redpanda(t)
	w := erasureWarehouse(t)
	seedErasureUser(t, w, "user-erase-app-3")
	s := baseSettings(t, brokers, map[string]string{"LOG_LEVEL": "warn"})
	admin := kafkaAdmin(t, brokers)
	group, dlq := s.Erasure.ConsumerGroup, s.Erasure.DLQTopic
	logs := captureStdout(t)

	produce(t, brokers, s.Erasure.EventsTopic,
		&kgo.Record{Key: []byte("bad-key"), Value: []byte("\xff\xff\xff\xff")},
		&kgo.Record{Key: []byte("user-erase-app-3"), Value: envelope(t, "evt-3", erasedType, "identity",
			marshal(t, &identityv1.UserErased{UserId: "user-erase-app-3", ErasedAt: timestamppb.Now()}))},
	)
	p := startProc(t, app.RunConsumer, s)

	testkit.Eventually(t, erasureWait, func() bool { return strings.Count(logs(), `"operation":"dead-letter record"`) >= 2 })
	committed, err := admin.FetchOffsets(context.Background(), group)
	require.NoError(t, err)
	_, found := committed.Lookup(s.Erasure.EventsTopic, 0)
	assert.False(t, found, "an offset was committed while the dead letter was not stored")
	assert.Zero(t, tombstones(t, w))
	assert.NotZero(t, mentions(t, w, "user-erase-app-3"))

	createTopic(t, admin, dlq)
	got := testkit.ReadAll(t, brokers, dlq, 1, erasureWait)
	assert.Equal(t, "bad-key", string(got[0].Key))
	testkit.Eventually(t, erasureWait, func() bool { return tombstones(t, w) == 1 })
	assert.Zero(t, mentions(t, w, "user-erase-app-3"))
	p.stopAndWait(t)
}
