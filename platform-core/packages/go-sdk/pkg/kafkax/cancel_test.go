package kafkax_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"
)

type flakyNetwork struct {
	muted  atomic.Bool
	refuse atomic.Bool
	mu     sync.Mutex
	conns  []net.Conn
}

type mutedConn struct {
	net.Conn
	muted *atomic.Bool
}

func (c mutedConn) Read(p []byte) (int, error) {
	for {
		n, err := c.Conn.Read(p)
		if err != nil || !c.muted.Load() {
			return n, err
		}
	}
}

func (f *flakyNetwork) dial(ctx context.Context, network, host string) (net.Conn, error) {
	if f.refuse.Load() {
		return nil, &net.OpError{Op: "dial", Net: network, Err: net.ErrClosed}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, host)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.conns = append(f.conns, conn)
	return mutedConn{Conn: conn, muted: &f.muted}, nil
}

func (f *flakyNetwork) closeAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		_ = c.Close()
	}
	f.conns = nil
}

func (f *flakyNetwork) producer(t *testing.T, brokers string, opts ...kgo.Opt) *kafkax.Producer {
	t.Helper()
	p, err := kafkax.NewProducer(config.Kafka{Brokers: brokers}, append(opts, kgo.AllowAutoTopicCreation(), kgo.Dialer(f.dial))...)
	if err != nil {
		t.Fatalf("NewProducer: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

func publishWithin(d time.Duration, p *kafkax.Producer, topic, value string) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return p.Publish(ctx, topic, []byte("k"), []byte(value))
}

func storedValues(t *testing.T, brokers, topic, last string) []string {
	t.Helper()
	c, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.ConsumeTopics(topic), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var values []string
	for !slices.Contains(values, last) {
		fetches := c.PollFetches(ctx)
		if ctx.Err() != nil {
			t.Fatalf("topic holds %v, never saw %q", values, last)
		}
		fetches.EachRecord(func(r *kgo.Record) { values = append(values, string(r.Value)) })
	}
	return values
}

func TestPublishHonoursDeadlineAndLosesNothing(t *testing.T) {
	brokers := testkit.Redpanda(t)

	for _, tc := range []struct {
		name, topic string
		crash       bool
	}{
		{"hung broker", "kafkax.cancel.hung", false},
		{"crashed broker", "kafkax.cancel.crashed", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var network flakyNetwork
			p := network.producer(t, brokers)
			if err := publishWithin(30*time.Second, p, tc.topic, "warm"); err != nil {
				t.Fatalf("warm-up publish: %v", err)
			}

			network.muted.Store(true)
			if tc.crash {
				time.AfterFunc(500*time.Millisecond, func() {
					network.refuse.Store(true)
					network.closeAll()
				})
			}
			start := time.Now()
			err := publishWithin(2*time.Second, p, tc.topic, "stuck")
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Publish = %v, want context.DeadlineExceeded", err)
			}
			if waited := time.Since(start); waited > 4*time.Second {
				t.Fatalf("Publish returned after %s, want about 2s", waited)
			}

			network.refuse.Store(false)
			network.muted.Store(false)
			network.closeAll()
			for _, v := range []string{"next", "last"} {
				if err := publishWithin(40*time.Second, p, tc.topic, v); err != nil {
					t.Fatalf("publish %q after recovery: %v", v, err)
				}
			}
			stored := storedValues(t, brokers, tc.topic, "last")
			for _, v := range []string{"warm", "next", "last"} {
				if !slices.Contains(stored, v) {
					t.Errorf("acknowledged record %q is missing, topic holds %v", v, stored)
				}
			}
		})
	}
}

func TestPublishCancelLeavesOtherPublishesAlone(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "kafkax.cancel.shared"
	var network flakyNetwork
	p := network.producer(t, brokers)
	if err := publishWithin(30*time.Second, p, topic, "warm"); err != nil {
		t.Fatalf("warm-up publish: %v", err)
	}

	network.muted.Store(true)
	cancelled, cancel := context.WithCancel(context.Background())
	defer cancel()
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- p.Publish(cancelled, topic, []byte("k"), []byte("cancelled")) }()
	time.Sleep(300 * time.Millisecond)
	go func() { second <- publishWithin(40*time.Second, p, topic, "waiting") }()
	time.Sleep(300 * time.Millisecond)
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled publish = %v, want context.Canceled", err)
	}
	network.muted.Store(false)
	network.closeAll()
	if err := <-second; err != nil {
		t.Fatalf("a publish with a live context failed: %v", err)
	}
	if stored := storedValues(t, brokers, topic, "waiting"); !slices.Contains(stored, "warm") {
		t.Fatalf("topic holds %v", stored)
	}
}

func TestPublishWithoutDeadlineEndsAtDeliveryTimeout(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "kafkax.cancel.timeout"
	var network flakyNetwork
	p := network.producer(t, brokers, kgo.RecordDeliveryTimeout(3*time.Second))
	if err := publishWithin(30*time.Second, p, topic, "warm"); err != nil {
		t.Fatalf("warm-up publish: %v", err)
	}

	network.muted.Store(true)
	done := make(chan error, 1)
	go func() { done <- p.Publish(context.Background(), topic, []byte("k"), []byte("stuck")) }()
	select {
	case err := <-done:
		if !errors.Is(err, kgo.ErrRecordTimeout) {
			t.Fatalf("Publish = %v, want kgo.ErrRecordTimeout", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("Publish still blocked 5s after the delivery timeout")
	}
}

type leaderMove struct {
	mu    sync.Mutex
	steps []string
}

func (l *leaderMove) next() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.steps) == 0 {
		return ""
	}
	step := l.steps[0]
	l.steps = l.steps[1:]
	return step
}

type leaderMoveConn struct {
	net.Conn
	move     *leaderMove
	mu       sync.Mutex
	versions map[uint32]int16
	pending  []byte
}

func (c *leaderMoveConn) Write(p []byte) (int, error) {
	if len(p) >= 12 && binary.BigEndian.Uint16(p[4:]) == uint16(kmsg.Produce) {
		c.mu.Lock()
		c.versions[binary.BigEndian.Uint32(p[8:])] = int16(binary.BigEndian.Uint16(p[6:]))
		c.mu.Unlock()
	}
	return c.Conn.Write(p)
}

func (c *leaderMoveConn) Read(p []byte) (int, error) {
	if len(c.pending) == 0 {
		frame, err := c.readFrame()
		if err != nil {
			return 0, err
		}
		c.pending = frame
	}
	n := copy(p, c.pending)
	c.pending = c.pending[n:]
	return n, nil
}

func (c *leaderMoveConn) readFrame() ([]byte, error) {
	size := make([]byte, 4)
	if _, err := io.ReadFull(c.Conn, size); err != nil {
		return nil, err
	}
	body := make([]byte, binary.BigEndian.Uint32(size))
	if _, err := io.ReadFull(c.Conn, body); err != nil {
		return nil, err
	}
	c.mu.Lock()
	version, isProduce := c.versions[binary.BigEndian.Uint32(body)]
	c.mu.Unlock()
	if !isProduce {
		return append(size, body...), nil
	}
	switch c.move.next() {
	case "drop":
		_ = c.Close()
		return nil, io.EOF
	case "not leader":
		time.Sleep(1500 * time.Millisecond)
		header := 4
		if version >= 9 {
			header = 5
		}
		resp := kmsg.NewPtrProduceResponse()
		resp.Version = version
		if err := resp.ReadFrom(body[header:]); err != nil {
			return nil, err
		}
		for i := range resp.Topics {
			for j := range resp.Topics[i].Partitions {
				resp.Topics[i].Partitions[j].ErrorCode = kerr.NotLeaderForPartition.Code
			}
		}
		body = resp.AppendTo(slices.Clone(body[:header]))
		binary.BigEndian.PutUint32(size, uint32(len(body)))
	}
	return append(size, body...), nil
}

func TestPublishAfterTimeoutSurvivesLeaderMove(t *testing.T) {
	brokers := testkit.Redpanda(t)

	for _, tc := range []struct {
		name, topic string
		steps       []string
		settle      time.Duration
	}{
		{"settled before the next publish", "kafkax.move.settled", []string{"drop", "not leader"}, 3 * time.Second},
		{"still pending at the next publish", "kafkax.move.pending", []string{"not leader"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var move leaderMove
			dial := func(ctx context.Context, network, host string) (net.Conn, error) {
				conn, err := (&net.Dialer{}).DialContext(ctx, network, host)
				if err != nil {
					return nil, err
				}
				return &leaderMoveConn{Conn: conn, move: &move, versions: map[uint32]int16{}}, nil
			}
			p, err := kafkax.NewProducer(config.Kafka{Brokers: brokers}, kgo.AllowAutoTopicCreation(), kgo.Dialer(dial))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			if err := publishWithin(30*time.Second, p, tc.topic, "warm"); err != nil {
				t.Fatalf("warm-up publish: %v", err)
			}

			move.mu.Lock()
			move.steps = tc.steps
			move.mu.Unlock()
			if err := publishWithin(time.Second, p, tc.topic, "stuck"); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Publish = %v, want context.DeadlineExceeded", err)
			}
			time.Sleep(tc.settle)
			for _, v := range []string{"next", "last"} {
				if err := publishWithin(30*time.Second, p, tc.topic, v); err != nil {
					t.Fatalf("publish %q: %v", v, err)
				}
			}
			if stored := storedValues(t, brokers, tc.topic, "last"); !slices.Contains(stored, "next") {
				t.Fatalf("acknowledged record \"next\" is missing, topic holds %v", stored)
			}
		})
	}
}

func TestPublishWithEndedContextSendsNothing(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "kafkax.cancel.ended"
	var network flakyNetwork
	p := network.producer(t, brokers)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Publish(ctx, topic, []byte("k"), []byte("unwanted")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Publish = %v, want context.Canceled", err)
	}
	if err := publishWithin(30*time.Second, p, topic, "last"); err != nil {
		t.Fatal(err)
	}
	if stored := storedValues(t, brokers, topic, "last"); len(stored) != 1 {
		t.Fatalf("topic holds %v, want only the live publish", stored)
	}
}

func TestPublishFailsFastWhenBufferIsFull(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic = "kafkax.cancel.full"
	var network flakyNetwork
	p := network.producer(t, brokers, kgo.MaxBufferedRecords(1))
	if err := publishWithin(30*time.Second, p, topic, "warm"); err != nil {
		t.Fatal(err)
	}
	network.muted.Store(true)
	if err := publishWithin(300*time.Millisecond, p, topic, "stuck"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Publish = %v, want context.DeadlineExceeded", err)
	}
	if err := publishWithin(10*time.Second, p, topic, "extra"); !errors.Is(err, kgo.ErrMaxBuffered) {
		t.Fatalf("Publish = %v, want kgo.ErrMaxBuffered", err)
	}
}
