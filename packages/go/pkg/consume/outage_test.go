package consume

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type stoppableBroker struct {
	down  atomic.Bool
	mu    sync.Mutex
	conns []net.Conn
}

func (b *stoppableBroker) dial(ctx context.Context, network, host string) (net.Conn, error) {
	if b.down.Load() {
		host = "127.0.0.1:1"
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, host)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.conns = append(b.conns, conn)
	return conn, nil
}

func (b *stoppableBroker) stop() {
	b.down.Store(true)
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.conns {
		_ = c.Close()
	}
	b.conns = nil
}

func (b *stoppableBroker) start() { b.down.Store(false) }

func committedOffset(t *testing.T, brokers, group, topic string) int64 {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	offsets, err := kadm.NewClient(client).FetchOffsets(ctx, group)
	if errors.Is(err, kerr.GroupIDNotFound) {
		return -1
	}
	if err != nil {
		t.Fatalf("fetch committed offsets: %v", err)
	}
	o, ok := offsets.Lookup(topic, 0)
	if !ok {
		return -1
	}
	return o.At
}

func waitCommitted(t *testing.T, brokers, group, topic string, want int64) {
	t.Helper()
	end := time.Now().Add(60 * time.Second)
	for {
		got := committedOffset(t, brokers, group, topic)
		if got == want {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("committed offset = %d, want %d", got, want)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

type checkedLoop interface {
	Run(context.Context) error
	Check(context.Context) error
}

func waitCheck(t *testing.T, loop checkedLoop, healthy bool) {
	t.Helper()
	end := time.Now().Add(60 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := loop.Check(ctx)
		cancel()
		if (err == nil) == healthy {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("Check = %v, want healthy = %t", err, healthy)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestBrokerStoppedBetweenHandlingAndCommit(t *testing.T) {
	brokers := testkit.Redpanda(t)

	for _, tc := range []struct {
		name string
		new  func(*testing.T, *kgo.Client, string, func(string)) checkedLoop
	}{
		{"consumer", func(t *testing.T, client *kgo.Client, dlq string, handle func(string)) checkedLoop {
			c, err := NewConsumer(client, func(_ context.Context, r Record) error {
				handle(string(r.Value))
				return nil
			}, nopDLQ{}, Options{DLQTopic: dlq})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}},
		{"batch consumer", func(t *testing.T, client *kgo.Client, dlq string, handle func(string)) checkedLoop {
			c, err := NewBatchConsumer(client, func(_ context.Context, rs []Record) error {
				for _, r := range rs {
					handle(string(r.Value))
				}
				return nil
			}, nopDLQ{}, BatchOptions{DLQTopic: dlq})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			topic := "outage." + tc.name[:5]
			group := "g-" + topic
			produceOne(t, brokers, topic, "first")

			var broker stoppableBroker
			client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, group, []string{topic},
				kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.Dialer(broker.dial))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()

			seen := make(chan string, 16)
			var stopOnce sync.Once
			loop := tc.new(t, client, topic+".dlq", func(v string) {
				stopOnce.Do(broker.stop)
				seen <- v
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- loop.Run(ctx) }()

			select {
			case v := <-seen:
				if v != "first" {
					t.Fatalf("handled %q, want first", v)
				}
			case <-time.After(40 * time.Second):
				t.Fatal("the first record was not handled")
			}
			select {
			case err := <-done:
				t.Fatalf("Run ended during the broker outage: %v", err)
			case <-time.After(commitTimeout + 5*time.Second):
			}
			waitCheck(t, loop, false)
			if got := committedOffset(t, brokers, group, topic); got > 0 {
				t.Fatalf("committed offset = %d during the outage", got)
			}

			broker.start()
			waitCommitted(t, brokers, group, topic, 1)
			waitCheck(t, loop, true)
			produceOne(t, brokers, topic, "second")
			waitCommitted(t, brokers, group, topic, 2)
			cancel()
			if err := <-done; err != nil {
				t.Fatalf("Run: %v", err)
			}
			close(seen)
			var later []string
			for v := range seen {
				later = append(later, v)
			}
			if !slices.Contains(later, "second") {
				t.Fatalf("handled after the outage: %v, want second", later)
			}
		})
	}
}

func TestBrokerStoppedWhileIdle(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const topic, group = "outage.idle", "g-outage.idle"
	produceOne(t, brokers, topic, "first")
	var broker stoppableBroker
	client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, group, []string{topic},
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.Dialer(broker.dial))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	c, err := NewConsumer(client, func(context.Context, Record) error { return nil }, nopDLQ{}, Options{DLQTopic: topic + ".dlq"})
	if err != nil {
		t.Fatal(err)
	}
	var polls atomic.Int64
	c.client = injectingClient{client, func(ctx context.Context, n int) kgo.Fetches {
		polls.Add(1)
		return client.PollRecords(ctx, n)
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()
	waitCommitted(t, brokers, group, topic, 1)
	waitCheck(t, c, true)

	broker.stop()
	before := polls.Load()
	waitCheck(t, c, false)
	select {
	case err := <-done:
		t.Fatalf("Run ended during the broker outage: %v", err)
	case <-time.After(10 * time.Second):
	}
	if n := polls.Load() - before; n > 100 {
		t.Errorf("polled %d times in 10 s of outage, want no busy loop", n)
	} else {
		t.Logf("polled %d times in 10 s of outage", n)
	}

	broker.start()
	produceOne(t, brokers, topic, "second")
	waitCommitted(t, brokers, group, topic, 2)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func transientBrokerErrors() []error {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	noHost := &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "redpanda", IsNotFound: true}}
	return []error{
		context.DeadlineExceeded, refused, noHost, io.EOF, io.ErrUnexpectedEOF, net.ErrClosed,
		kerr.CoordinatorNotAvailable, kerr.NotCoordinator, kerr.CoordinatorLoadInProgress, kerr.RequestTimedOut,
		kgo.ErrRecordTimeout, kgo.ErrRecordRetries, kgo.ErrMaxBuffered,
	}
}

func TestTransientCommitErrorIsRetriedWithoutHandlingAgain(t *testing.T) {
	for _, transient := range transientBrokerErrors() {
		t.Run(transient.Error(), func(t *testing.T) {
			wrapped := fmt.Errorf("commit: %w", transient)
			want := []string{"poll", "commit", "commit", "commit", "allow"}
			check := func(fc *fakeClient, clk *fakeClock, handled int) {
				t.Helper()
				events, commits := fc.snapshot()
				if len(events) < len(want) || !slices.Equal(events[:len(want)], want) {
					t.Errorf("events = %v, want %v: rebalances stay blocked until the commit is done", events, want)
				}
				if got := commitOffsets(commits)[0]; !slices.Equal(got, []int64{1, 1, 1}) {
					t.Errorf("commits = %v, want offset 1 three times", got)
				}
				if !slices.Equal(clk.delays, []time.Duration{time.Millisecond, 2 * time.Millisecond}) {
					t.Errorf("delays = %v, want a doubling backoff", clk.delays)
				}
				if handled != 2 {
					t.Errorf("handled %d records, want 2: a commit retry never runs the handler again", handled)
				}
			}

			fc, clk, handled := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 2})), newFakeClock(), 0
			fc.commitErrs = []error{wrapped, wrapped}
			c, _ := newConsumer(fc, "g", func(context.Context, Record) error { handled++; return nil }, nopDLQ{}, fastOpts())
			c.clock = clk.clock()
			if err := runUntil(t, c.Run, func() { fc.waitForPolls(t, 2) }); err != nil {
				t.Fatalf("Consumer.Run = %v, want nil", err)
			}
			check(fc, clk, handled)

			fb, bclk, bhandled := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 2})), newFakeClock(), 0
			fb.commitErrs = []error{wrapped, wrapped}
			b, _ := newBatchConsumer(fb, "g", func(_ context.Context, rs []Record) error { bhandled += len(rs); return nil }, nopDLQ{}, fastBatchOpts())
			b.clock = bclk.clock()
			if err := runUntil(t, b.Run, func() { fb.waitForPolls(t, 2) }); err != nil {
				t.Fatalf("BatchConsumer.Run = %v, want nil", err)
			}
			check(fb, bclk, bhandled)
		})
	}
}

type flakyDLQ struct {
	recordingDLQ
	errs []error
}

func (d *flakyDLQ) PublishRecord(ctx context.Context, r *kgo.Record) error {
	if len(d.errs) > 0 {
		err := d.errs[0]
		d.errs = d.errs[1:]
		return err
	}
	return d.recordingDLQ.PublishRecord(ctx, r)
}

func TestTransientDeadLetterErrorIsRetried(t *testing.T) {
	down := fmt.Errorf("produce: %w", kgo.ErrRecordTimeout)
	poison := Permanent(errors.New("poison"))

	fc, dlq := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1})), &flakyDLQ{errs: []error{down, down}}
	handled := 0
	c, _ := newConsumer(fc, "g", func(context.Context, Record) error { handled++; return poison }, dlq, fastOpts())
	if err := runUntil(t, c.Run, func() { fc.waitForPolls(t, 2) }); err != nil {
		t.Fatalf("Consumer.Run = %v, want nil", err)
	}
	if _, commits := fc.snapshot(); len(dlq.records()) != 1 || len(commits) != 1 || handled != 1 {
		t.Errorf("dead-lettered %d, commits %d, handled %d; want 1 each", len(dlq.records()), len(commits), handled)
	}

	fb, bdlq := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 2})), &flakyDLQ{errs: []error{down, down}}
	b, _ := newBatchConsumer(fb, "g", func(context.Context, []Record) error { return poison }, bdlq, fastBatchOpts())
	if err := runUntil(t, b.Run, func() { fb.waitForPolls(t, 2) }); err != nil {
		t.Fatalf("BatchConsumer.Run = %v, want nil", err)
	}
	if _, commits := fb.snapshot(); len(bdlq.records()) != 2 || len(commits) != 1 {
		t.Errorf("dead-lettered %d, commits %d; want 2 and 1", len(bdlq.records()), len(commits))
	}
}

func TestContextEndStopsTheCommitRetry(t *testing.T) {
	fc := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1}))
	fc.commitErrs = slices.Repeat([]error{context.DeadlineExceeded}, 1000)
	o := fastOpts()
	o.Logger = slog.New(slog.DiscardHandler)
	c, _ := newConsumer(fc, "g", func(context.Context, Record) error { return nil }, nopDLQ{}, o)
	if err := runUntil(t, c.Run, func() { fc.waitForEvent(t, "commit", 3) }); err != nil {
		t.Fatalf("Run = %v, want nil when ctx ends", err)
	}
	if events, _ := fc.snapshot(); events[len(events)-1] != "allow" {
		t.Fatalf("events = %v, want rebalances allowed at the end", events)
	}
}

func TestErrorsNoRetryCanFixStayFatal(t *testing.T) {
	for _, fatal := range []error{
		kerr.GroupAuthorizationFailed, kerr.TopicAuthorizationFailed, kerr.MessageTooLarge, kerr.OffsetMetadataTooLarge, kgo.ErrClientClosed,
	} {
		t.Run(fatal.Error(), func(t *testing.T) {
			fc := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1}))
			fc.commitErrs = []error{fatal}
			c, _ := newConsumer(fc, "g", func(context.Context, Record) error { return nil }, nopDLQ{}, fastOpts())
			if err := c.Run(context.Background()); !errors.Is(err, fatal) {
				t.Errorf("Run = %v, want the commit error", err)
			}
			if err := c.Check(context.Background()); !errors.Is(err, fatal) {
				t.Errorf("Check = %v, want the commit error", err)
			}

			fd := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1}))
			d, _ := newConsumer(fd, "g", func(context.Context, Record) error { return Permanent(errors.New("poison")) }, &recordingDLQ{err: fatal}, fastOpts())
			if err := d.Run(context.Background()); !errors.Is(err, fatal) {
				t.Errorf("Run = %v, want the dead-letter error", err)
			}
		})
	}
}

func TestCheckReportsBrokerState(t *testing.T) {
	ctx := context.Background()
	fetchError := func(err error) kgo.Fetches {
		return kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: "orders", Partitions: []kgo.FetchPartition{{Partition: 0, Err: err}}}}}}
	}
	fc, clk := newFakeClient(), newFakeClock()
	c, _ := newConsumer(fc, "g", func(context.Context, Record) error { return nil }, nopDLQ{}, fastOpts())
	c.clock = clk.clock()
	if err := c.Check(ctx); err != nil {
		t.Fatalf("Check = %v, want nil", err)
	}

	fc.pingErr = errors.New("no broker")
	if err := c.Check(ctx); !errors.Is(err, fc.pingErr) {
		t.Fatalf("Check = %v, want the ping error", err)
	}
	fc.pingErr = nil

	c.state.fetched(fetchError(kerr.TopicAuthorizationFailed), clk.now())
	if err := c.Check(ctx); !errors.Is(err, kerr.TopicAuthorizationFailed) {
		t.Fatalf("Check = %v, want the fetch error", err)
	}
	clk.sleep(ctx, fetchErrorWindow)
	if err := c.Check(ctx); err != nil {
		t.Fatalf("Check = %v after the fetch error window, want nil", err)
	}
	c.state.fetched(fetchError(kerr.IllegalGeneration), clk.now())
	if err := c.Check(ctx); err != nil {
		t.Fatalf("Check = %v, want nil: a rebalance is not an outage", err)
	}
}

func TestCheckFailsWhileACommitIsRetried(t *testing.T) {
	fc := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1}))
	fc.commitErrs = []error{context.DeadlineExceeded}
	c, _ := newConsumer(fc, "g", func(context.Context, Record) error { return nil }, nopDLQ{}, fastOpts())
	var during error
	c.clock.sleep = func(ctx context.Context, _ time.Duration) bool {
		during = c.Check(ctx)
		return true
	}
	if err := runUntil(t, c.Run, func() { fc.waitForPolls(t, 2) }); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !errors.Is(during, context.DeadlineExceeded) {
		t.Errorf("Check during the retry = %v, want the commit error", during)
	}
	if err := c.Check(context.Background()); err != nil {
		t.Errorf("Check after the commit = %v, want nil", err)
	}
}

func TestCommitForADeletedTopicIsDropped(t *testing.T) {
	brokers := testkit.Redpanda(t)
	const gone, healthy, group = "outage.gone", "outage.healthy", "g-outage.gone"
	produceOne(t, brokers, gone, "first")
	produceOne(t, brokers, healthy, "seed")

	client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, group, []string{gone, healthy},
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var deleteOnce sync.Once
	c, err := NewConsumer(client, func(ctx context.Context, r Record) error {
		if r.Topic == gone {
			deleteOnce.Do(func() {
				admin, err := kgo.NewClient(kgo.SeedBrokers(brokers))
				if err != nil {
					t.Errorf("admin client: %v", err)
					return
				}
				defer admin.Close()
				if _, err := kadm.NewClient(admin).DeleteTopic(ctx, gone); err != nil {
					t.Errorf("delete topic: %v", err)
				}
			})
		}
		return nil
	}, nopDLQ{}, Options{DLQTopic: "outage.gone.dlq", MaxPollRecords: 1, MaxBackoff: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	waitCommitted(t, brokers, group, healthy, 1)
	produceOne(t, brokers, healthy, "second")
	waitCommitted(t, brokers, group, healthy, 2)
	select {
	case err := <-done:
		t.Fatalf("Run ended because a topic was deleted: %v", err)
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestCommitForAnUnknownTopicIsRetriedForABoundedTime(t *testing.T) {
	for _, unknown := range []error{kerr.UnknownTopicOrPartition, kerr.UnknownTopicID} {
		t.Run(unknown.Error(), func(t *testing.T) {
			opts, logs := fastOpts(), &bytes.Buffer{}
			opts.MaxBackoff, opts.Logger = time.Second, slog.New(slog.NewTextHandler(logs, nil))

			fc, clk := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1})), newFakeClock()
			fc.commitErrs = slices.Repeat([]error{unknown}, 500)
			start := clk.now()
			c, _ := newConsumer(fc, "g", func(context.Context, Record) error { return nil }, nopDLQ{}, opts)
			c.clock = clk.clock()
			if err := runUntil(t, c.Run, func() { fc.waitForPolls(t, 2) }); err != nil {
				t.Fatalf("Run = %v, want nil", err)
			}
			if waited := clk.now().Sub(start); waited < 20*time.Second || waited > 21*time.Second {
				t.Errorf("commit given up after %v, want 20 s", waited)
			}
			if err := c.Check(context.Background()); err != nil {
				t.Errorf("Check after the dropped commit = %v, want nil", err)
			}
			if !strings.Contains(logs.String(), `level=ERROR msg="consume: commit dropped; its topic does not exist"`) {
				t.Error("the dropped commit was not logged at ERROR")
			}

			back, bclk := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1})), newFakeClock()
			back.commitErrs = []error{unknown, unknown}
			b, _ := newBatchConsumer(back, "g", func(context.Context, []Record) error { return nil }, nopDLQ{}, fastBatchOpts())
			b.clock = bclk.clock()
			if err := runUntil(t, b.Run, func() { back.waitForPolls(t, 2) }); err != nil {
				t.Fatalf("BatchConsumer.Run = %v, want nil", err)
			}
			if _, commits := back.snapshot(); len(commits) != 3 {
				t.Errorf("commits = %d, want 3: a topic that comes back is committed", len(commits))
			}
		})
	}
}

func TestLastingWriteFailureIsLoggedAtError(t *testing.T) {
	opts, logs := fastOpts(), &bytes.Buffer{}
	opts.Logger = slog.New(slog.NewTextHandler(logs, nil))
	fc := newFakeClient(fetchOf("orders", span{partition: 0, from: 0, count: 1}))
	fc.commitErrs = slices.Repeat([]error{kerr.CoordinatorNotAvailable}, 12)
	c, _ := newConsumer(fc, "g", func(context.Context, Record) error { return nil }, nopDLQ{}, opts)
	c.clock = newFakeClock().clock()
	if err := runUntil(t, c.Run, func() { fc.waitForPolls(t, 2) }); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	const msg = `msg="consume: broker write failed; will retry"`
	if n := strings.Count(logs.String(), "level=WARN "+msg); n != 10 {
		t.Errorf("%d warnings, want 10", n)
	}
	if n := strings.Count(logs.String(), "level=ERROR "+msg); n != 2 {
		t.Errorf("%d errors, want 2 after the tenth attempt", n)
	}
}
