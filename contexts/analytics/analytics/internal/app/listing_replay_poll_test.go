package app

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type cuttableNetwork struct {
	mu    sync.Mutex
	down  bool
	conns []net.Conn
}

func (n *cuttableNetwork) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.down {
		return nil, &net.OpError{Op: "dial", Net: network, Err: context.DeadlineExceeded}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
	if err == nil {
		n.conns = append(n.conns, conn)
	}
	return conn, err
}

func (n *cuttableNetwork) cut() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.down = true
	for _, conn := range n.conns {
		_ = conn.Close()
	}
}

func (p *replayProgress) assignedCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.assigned)
}

func TestReplayPoll_ALostGroupSessionIsAnError(t *testing.T) {
	const topic = "listing.events"
	brokers := testkit.Redpanda(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.AllowAutoTopicCreation())
	require.NoError(t, err)
	defer producer.Close()
	require.NoError(t, producer.ProduceSync(ctx, &kgo.Record{Topic: topic, Value: []byte("v")}).FirstErr())

	progress := newReplayProgress(time.Now)
	progress.track(map[int32]int64{0: 5})
	network := &cuttableNetwork{}
	opts := append(replayGroupOpts(topic, progress),
		kgo.Dialer(network.dial), kgo.HeartbeatInterval(200*time.Millisecond), kgo.RetryTimeout(time.Second))
	client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, "listing-replay-poll-test", []string{topic}, opts...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = kafkax.Closer(client)(context.Background()) })
	handle := func(context.Context, []consume.Record) error { return nil }

	for progress.assignedCount() == 0 {
		_, err := replayPoll(ctx, client, progress, handle)
		require.NoError(t, err)
	}
	network.cut()
	lost := time.Now().Add(30 * time.Second)
	for err == nil && time.Now().Before(lost) {
		_, err = replayPoll(ctx, client, progress, handle)
	}

	assert.Zero(t, progress.assignedCount(), "a lost partition must not count as assigned")
	var session *kgo.ErrGroupSession
	require.ErrorAs(t, err, &session, "the poll must report the lost group session")
	require.ErrorIs(t, err, context.DeadlineExceeded, "the session must have ended in a dial timeout")
}
