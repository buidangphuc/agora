package kafkax

import (
	"context"
	"strings"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestSpansDoNotCarryTheRecordKey(t *testing.T) {
	const rawKey = "user-42-raw"
	spans := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = tp.Shutdown(context.Background())
	})

	produced := &kgo.Record{Topic: "t", Key: []byte(rawKey), Value: []byte("v"), Context: context.Background()}
	fetched := &kgo.Record{Topic: "t", Key: []byte(rawKey), Value: []byte("v"), Context: context.Background()}
	for _, h := range hooks("g") {
		if b, ok := h.(kgo.HookProduceRecordBuffered); ok {
			b.OnProduceRecordBuffered(produced)
		}
		if u, ok := h.(kgo.HookProduceRecordUnbuffered); ok {
			u.OnProduceRecordUnbuffered(produced, nil)
		}
		if b, ok := h.(kgo.HookFetchRecordBuffered); ok {
			b.OnFetchRecordBuffered(fetched)
		}
		if u, ok := h.(kgo.HookFetchRecordUnbuffered); ok {
			u.OnFetchRecordUnbuffered(fetched, true)
		}
	}

	ended := spans.Ended()
	if len(ended) != 2 {
		t.Fatalf("got %d spans, want a publish and a receive span", len(ended))
	}
	for _, s := range ended {
		for _, a := range s.Attributes() {
			if strings.Contains(a.Value.String(), rawKey) {
				t.Errorf("span %q carries the raw key in %s", s.Name(), a.Key)
			}
		}
	}
}
