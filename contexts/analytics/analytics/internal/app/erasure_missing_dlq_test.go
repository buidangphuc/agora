package app_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) count(text string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.Count(b.buf.Bytes(), []byte(text))
}

func captureStdout(t *testing.T) *lockedBuffer {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	stdout := os.Stdout
	os.Stdout = w
	out := &lockedBuffer{}
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, _ = io.Copy(out, r)
	}()
	t.Cleanup(func() {
		os.Stdout = stdout
		_ = w.Close()
		<-copied
		_ = r.Close()
	})
	return out
}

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

	testkit.Eventually(t, erasureWait, func() bool { return logs.count(`"operation":"dead-letter record"`) >= 2 })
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
