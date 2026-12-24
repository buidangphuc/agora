package index_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/vectorsweep"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

type textEmbedder struct {
	mu     sync.Mutex
	down   bool
	texts  []string
	before func()
}

func (e *textEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	if e.before != nil {
		e.before()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.texts = append(e.texts, text)
	if e.down {
		return nil, errors.New("model server down")
	}
	return textVector(text), nil
}

func (e *textEmbedder) EmbedBatch(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("not used")
}

func textVector(text string) []float32 {
	v := make([]float32, 384)
	for i, c := range []byte(text) {
		v[(i*31+int(c))%384]++
	}
	return v
}

func pendingDoc(id, title string, version int64) index.ListingDoc {
	d := liveDoc(id, title, version)
	d.Description = "desc"
	d.VectorPending = true
	return d
}

func runSweep(t *testing.T, idx vectorsweep.Store, e vectorsweep.Embedder) string {
	t.Helper()
	var logs bytes.Buffer
	if err := vectorsweep.New(idx, e, slog.New(slog.NewTextHandler(&logs, nil))).Sweep(context.Background()); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	return logs.String()
}

func wantVectorOf(t *testing.T, src map[string]any, text string) {
	t.Helper()
	if src["vector_pending"] != false {
		t.Errorf("vector_pending = %v, want false", src["vector_pending"])
	}
	got, _ := src["embedding"].([]any)
	want := textVector(text)
	if len(got) != len(want) {
		t.Fatalf("embedding has %d dimensions, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != float64(want[i]) {
			t.Fatalf("embedding is not the vector of %q (dimension %d: %v, want %v)", text, i, got[i], want[i])
		}
	}
}

func TestIT_VectorSweep_ListingIndexedDuringAnOutageBecomesSearchable(t *testing.T) {
	idx, url, name := readyIndex(t)
	ctx := context.Background()
	embed := &textEmbedder{down: true}
	handler := events.NewListingEventHandler(idx, embed, nil)
	at := time.Now()
	payload, err := proto.Marshal(&listingv1.ListingChanged{
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_CREATED,
		Listing: &listingv1.Listing{
			Id: "l1", Title: "Tai nghe", Description: "chống ồn", SellerId: "s1", Price: 100, Stock: 3,
			Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	env, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "e1", Type: "platform.listing.v1.ListingChanged", OccurredAt: timestamppb.New(at), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := handler(ctx, consume.Record{Value: env}); err != nil {
		t.Fatalf("handler: %v", err)
	}
	find := func() []string {
		res, err := idx.SearchVector(ctx, textVector("Tai nghe chống ồn"), nil, "", 0, 0, 0, searchv1.SortBy_SORT_BY_UNSPECIFIED, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		return hitIDs(res)
	}
	before := mustSource(t, url, name, "l1")
	if before["vector_pending"] != true || len(find()) != 0 {
		t.Fatalf("precondition: want a pending document that semantic search misses, got %v", before)
	}

	if logs := runSweep(t, idx, embed); strings.Count(logs, "\n") != 1 || strings.Contains(logs, "nghe") {
		t.Errorf("want one log line without listing text, got:\n%s", logs)
	}
	if src := mustSource(t, url, name, "l1"); src["vector_pending"] != true || src["embedding"] != nil {
		t.Fatalf("a sweep during the outage wrote the document: %v", src)
	}

	embed.down = false
	runSweep(t, idx, embed)
	after := mustSource(t, url, name, "l1")
	wantVectorOf(t, after, embed.texts[0])
	if got := find(); !slices.Equal(got, []string{"l1"}) {
		t.Errorf("semantic search after the sweep = %v, want l1", got)
	}
	for _, k := range []string{"version", "created_at", "stock", "stock_version", "title", "description", "status", "price"} {
		if before[k] == nil || before[k] != after[k] {
			t.Errorf("%s changed from %v to %v", k, before[k], after[k])
		}
	}
}

func TestIT_VectorSweep_EventBetweenReadAndWriteWins(t *testing.T) {
	idx, url, name := readyIndex(t)
	upsert(t, idx, pendingDoc("l1", "old title", 100))
	embed := &textEmbedder{}
	embed.before = func() {
		embed.before = nil
		upsert(t, idx, pendingDoc("l1", "new title", 200))
	}
	runSweep(t, idx, embed)
	src := mustSource(t, url, name, "l1")
	if src["title"] != "new title" || src["vector_pending"] != true || src["embedding"] != nil {
		t.Fatalf("the sweep wrote a vector of the old text: %v", src)
	}
	runSweep(t, idx, embed)
	wantVectorOf(t, mustSource(t, url, name, "l1"), "new title desc")
}

func TestIT_VectorSweep_TombstoneStaysATombstone(t *testing.T) {
	idx, url, name := readyIndex(t)
	seedRaw(t, url, name, "gone", `{"id":"gone","status":"deleted","version":5,"tombstoned_at":1,"title":"x","vector_pending":true}`)
	upsert(t, idx, pendingDoc("l1", "phone", 100))
	upsert(t, idx, pendingDoc("l2", "phone", 100))
	embed := &textEmbedder{}
	embed.before = func() {
		embed.before = nil
		del(t, idx, "l1", 200)
		if code, b := osDo(t, http.MethodDelete, url+"/"+name+"/_doc/l2?refresh=true", ""); code != http.StatusOK {
			t.Fatalf("remove l2: %d %s", code, b)
		}
	}
	runSweep(t, idx, embed)
	wantTombstone(t, url, name, "l1", 200)
	if src := mustSource(t, url, name, "l1"); src["embedding"] != nil || src["vector_pending"] != nil {
		t.Errorf("tombstone got a vector: %v", src)
	}
	if src := mustSource(t, url, name, "gone"); src["embedding"] != nil || src["status"] != "deleted" {
		t.Errorf("a stored tombstone was swept: %v", src)
	}
	if _, ok := getSource(t, url, name, "l2"); ok {
		t.Error("the sweep recreated a removed document")
	}
	if len(embed.texts) != 2 {
		t.Errorf("embedded %d texts, want 2", len(embed.texts))
	}
}

func TestIT_VectorSweep_PagesThroughMoreThanOneBatchWithTwoReplicas(t *testing.T) {
	idx, url, name := readyIndex(t)
	total := vectorsweep.BatchSize + 25
	var body strings.Builder
	for i := range total {
		fmt.Fprintf(&body, "{\"index\":{\"_id\":\"l%d\"}}\n{\"id\":\"l%d\",\"status\":\"published\",\"title\":\"item %d\",\"description\":\"desc\",\"version\":7,\"vector_pending\":true}\n", i, i, i)
	}
	if code, res := osDo(t, http.MethodPost, url+"/"+name+"/_bulk?refresh=true", body.String()); code != http.StatusOK || strings.Contains(res, `"errors":true`) {
		t.Fatalf("bulk: %d %.300s", code, res)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			errs[i] = vectorsweep.New(idx, &textEmbedder{}, slog.New(slog.DiscardHandler)).Sweep(context.Background())
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	for i := range total {
		src := mustSource(t, url, name, fmt.Sprintf("l%d", i))
		wantVectorOf(t, src, fmt.Sprintf("item %d desc", i))
		if v, _ := num(src, "version"); v != 7 {
			t.Fatalf("version = %d, want 7", v)
		}
	}
	left, err := idx.PendingVectors(context.Background(), "", 10)
	if err != nil || len(left) != 0 {
		t.Errorf("still pending after the sweep: %v, %v", left, err)
	}
}
