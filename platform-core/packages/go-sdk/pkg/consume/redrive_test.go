package consume_test

import (
	"context"
	"errors"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"
)

func produceDead(t *testing.T, brokers, dlqTopic, key, value, source string) {
	t.Helper()
	headers := []kgo.RecordHeader{
		{Key: "x-h", Value: []byte("hv")},
		{Key: kafkax.HeaderDLQError, Value: []byte("boom")},
		{Key: kafkax.HeaderDLQSourcePartition, Value: []byte("0")},
		{Key: kafkax.HeaderDLQSourceOffset, Value: []byte("7")},
	}
	if source != "" {
		headers = append(headers, kgo.RecordHeader{Key: kafkax.HeaderDLQSourceTopic, Value: []byte(source)})
	}
	produce(t, brokers, dlqTopic, key, value, headers...)
}

func redriveRun(t *testing.T, brokers, dlqTopic, group string, p consume.DLQProducer, o consume.RedriveOptions) (consume.RedriveReport, error) {
	t.Helper()
	client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, group, []string{dlqTopic})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	return consume.Redrive(ctx, client, p, o)
}

func realProducer(t *testing.T, brokers string) *kafkax.Producer {
	t.Helper()
	p, err := kafkax.NewProducer(config.Kafka{Brokers: brokers}, kgo.AllowAutoTopicCreation())
	if err != nil {
		t.Fatalf("producer: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

func readTopic(t *testing.T, brokers, topic string, n int) []*kgo.Record {
	t.Helper()
	client, err := kafkax.NewConsumerClient(config.Kafka{Brokers: brokers}, "", []string{topic})
	if err != nil {
		t.Fatalf("reader: %v", err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	var out []*kgo.Record
	for len(out) < n {
		f := client.PollFetches(ctx)
		if ctx.Err() != nil {
			t.Fatalf("read %s: got %d records, want %d", topic, len(out), n)
		}
		out = append(out, f.Records()...)
	}
	return out
}

func TestRedriveReturnsRecordsToSourceTopic(t *testing.T) {
	brokers := testkit.Redpanda(t)
	produceDead(t, brokers, "rd1.dlq", "k1", "v1", "rd1")
	produceDead(t, brokers, "rd1.dlq", "k2", "v2", "rd1")
	p := realProducer(t, brokers)

	rep, err := redriveRun(t, brokers, "rd1.dlq", "g-rd1", p, consume.RedriveOptions{})
	if err != nil {
		t.Fatalf("Redrive: %v", err)
	}
	if rep != (consume.RedriveReport{Read: 2, Republished: 2}) {
		t.Fatalf("report = %+v, want Read 2 Republished 2", rep)
	}

	recs := readTopic(t, brokers, "rd1", 2)
	for i, want := range [][2]string{{"k1", "v1"}, {"k2", "v2"}} {
		r := recs[i]
		if string(r.Key) != want[0] || string(r.Value) != want[1] {
			t.Fatalf("record %d = %q %q, want %v", i, r.Key, r.Value, want)
		}
		hv := ""
		for _, h := range r.Headers {
			if len(h.Key) >= 4 && h.Key[:4] == "dlq-" {
				t.Fatalf("record %d kept header %s", i, h.Key)
			}
			if h.Key == "x-h" {
				hv = string(h.Value)
			}
		}
		if hv != "hv" {
			t.Fatalf("record %d lost its x-h header", i)
		}
	}

	rep, err = redriveRun(t, brokers, "rd1.dlq", "g-rd1", p, consume.RedriveOptions{})
	if err != nil {
		t.Fatalf("second Redrive: %v", err)
	}
	if rep != (consume.RedriveReport{}) {
		t.Fatalf("second report = %+v, want nothing", rep)
	}
}

func TestRedriveDryRunCommitsNothing(t *testing.T) {
	brokers := testkit.Redpanda(t)
	produceDead(t, brokers, "rd2.dlq", "k1", "v1", "rd2")
	produceDead(t, brokers, "rd2.dlq", "k2", "v2", "rd2")
	fake := newFakeDLQ()

	rep, err := redriveRun(t, brokers, "rd2.dlq", "g-rd2", fake, consume.RedriveOptions{DryRun: true})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if rep.Read != 2 || rep.Republished != 2 || rep.Skipped != 0 {
		t.Fatalf("dry report = %+v, want Read 2 Republished 2", rep)
	}
	if n := len(fake.records()); n != 0 {
		t.Fatalf("dry run produced %d records", n)
	}

	rep, err = redriveRun(t, brokers, "rd2.dlq", "g-rd2", fake, consume.RedriveOptions{})
	if err != nil {
		t.Fatalf("real run: %v", err)
	}
	if rep.Republished != 2 || len(fake.records()) != 2 {
		t.Fatalf("real report = %+v with %d produced, want both records republished", rep, len(fake.records()))
	}
}

func TestRedriveDoesNotCommitFailedPublish(t *testing.T) {
	brokers := testkit.Redpanda(t)
	produceDead(t, brokers, "rd3.dlq", "k1", "v1", "rd3")
	failing := newFakeDLQ()
	failing.err = errors.New("broker down")

	rep, err := redriveRun(t, brokers, "rd3.dlq", "g-rd3", failing, consume.RedriveOptions{})
	if err == nil {
		t.Fatal("Redrive returned nil for a failed publish")
	}
	if rep.Read != 1 || rep.Republished != 0 {
		t.Fatalf("report = %+v, want Read 1 Republished 0", rep)
	}

	rep, err = redriveRun(t, brokers, "rd3.dlq", "g-rd3", realProducer(t, brokers), consume.RedriveOptions{})
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if rep.Read != 1 || rep.Republished != 1 {
		t.Fatalf("retry report = %+v, want the failed record read again and republished", rep)
	}
}

func TestRedriveSkipsRecordWithoutSource(t *testing.T) {
	brokers := testkit.Redpanda(t)
	produceDead(t, brokers, "rd4.dlq", "k1", "v1", "")
	fake := newFakeDLQ()

	rep, err := redriveRun(t, brokers, "rd4.dlq", "g-rd4", fake, consume.RedriveOptions{})
	if err != nil {
		t.Fatalf("Redrive: %v", err)
	}
	if rep != (consume.RedriveReport{Read: 1, Skipped: 1}) || len(fake.records()) != 0 {
		t.Fatalf("report = %+v with %d produced, want one skipped record", rep, len(fake.records()))
	}

	rep, err = redriveRun(t, brokers, "rd4.dlq", "g-rd4", fake, consume.RedriveOptions{})
	if err != nil {
		t.Fatalf("second Redrive: %v", err)
	}
	if rep != (consume.RedriveReport{}) {
		t.Fatalf("second report = %+v, want the skipped offset committed", rep)
	}
}

func TestRedriveTargetTopicAndMax(t *testing.T) {
	brokers := testkit.Redpanda(t)
	produceDead(t, brokers, "rd5.dlq", "k1", "v1", "")
	produceDead(t, brokers, "rd5.dlq", "k2", "v2", "")
	fake := newFakeDLQ()

	rep, err := redriveRun(t, brokers, "rd5.dlq", "g-rd5", fake, consume.RedriveOptions{TargetTopic: "rd5.target", Max: 1})
	if err != nil {
		t.Fatalf("Redrive: %v", err)
	}
	recs := fake.records()
	if rep.Republished != 1 || len(recs) != 1 || recs[0].Topic != "rd5.target" {
		t.Fatalf("report = %+v, produced = %v, want one record on rd5.target", rep, recs)
	}

	rep, err = redriveRun(t, brokers, "rd5.dlq", "g-rd5", fake, consume.RedriveOptions{TargetTopic: "rd5.target"})
	if err != nil {
		t.Fatalf("second Redrive: %v", err)
	}
	if rep.Republished != 1 || string(fake.records()[1].Key) != "k2" {
		t.Fatalf("second report = %+v, want the remaining record", rep)
	}
}
