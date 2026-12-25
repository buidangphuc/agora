package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index/indextest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type replayedDoc struct {
	Title         string    `json:"title"`
	Price         int64     `json:"price"`
	Status        string    `json:"status"`
	Embedding     []float32 `json:"embedding"`
	VectorPending *bool     `json:"vector_pending"`
}

func storedDoc(t *testing.T, url string) (replayedDoc, bool) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return replayedDoc{}, false
	}
	var out struct {
		Source replayedDoc `json:"_source"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out.Source, true
}

func embedServer(t *testing.T, vec []float32) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Texts []string `json:"texts"`
		}
		if r.URL.Path != "/embed" || json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		out := make([][]float32, len(in.Texts))
		for i := range out {
			out[i] = vec
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": out})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestNewGroupRebuildsAnIndexWithEmbeddings(t *testing.T) {
	vec := make([]float32, 384)
	vec[0], vec[383] = 0.6, 0.8
	brokers := testkit.Redpanda(t)
	s := indexerSettings(t, brokers, indextest.URL(t))
	s.Retrieval.ModelServerURL = embedServer(t, vec)
	listing := &listingv1.Listing{
		Id: "l-replayed", Title: "old listing", Description: "from the topic", Price: 120000, SellerId: "s1",
		Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
	}
	produceRecord(t, brokers, idxTopic, []byte(listing.GetId()), envelope(t, "platform.listing.v1.ListingChanged",
		&listingv1.ListingChanged{ChangeType: listingv1.ChangeType_CHANGE_TYPE_CREATED, Listing: listing}))

	run := strconv.FormatInt(time.Now().UnixNano(), 10)
	for _, generation := range []string{"first", "rebuilt"} {
		s.OpenSearch.Index = "it-replay-" + generation + "-" + run
		s.Events.ConsumerGroup = "replay-" + generation
		s.Events.ErasureConsumerGroup = "replay-erasure-" + generation
		s.Port = testkit.FreePort(t)
		t.Cleanup(func() { deleteIndex(t, s.OpenSearch.URL+"/"+s.OpenSearch.Index) })
		cancel, done := startRunIndexer(t, s)

		var got replayedDoc
		testkit.Eventually(t, idxWait, func() bool {
			var ok bool
			got, ok = storedDoc(t, s.OpenSearch.URL+"/"+s.OpenSearch.Index+"/_doc/"+listing.GetId())
			return ok
		})
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("%s indexer = %v, want nil after cancel", generation, err)
		}

		if got.Title != listing.GetTitle() || got.Price != listing.GetPrice() || got.Status != "published" {
			t.Errorf("%s document = %+v, want the listing of the event", generation, got)
		}
		if len(got.Embedding) != 384 || got.Embedding[0] != vec[0] || got.Embedding[383] != vec[383] {
			t.Errorf("%s embedding has %d values, want the 384 of the model server", generation, len(got.Embedding))
		}
		if got.VectorPending != nil && *got.VectorPending {
			t.Errorf("%s document still waits for its vector", generation)
		}
	}
}

func deleteIndex(t *testing.T, url string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
}
