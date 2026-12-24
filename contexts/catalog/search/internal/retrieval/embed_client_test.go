package retrieval_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
)

func TestHTTPEmbedClient_EmbedSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embed" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"embeddings": [[0.1, 0.2, 0.3]]}`))
	}))
	defer srv.Close()

	client := retrieval.NewHTTPEmbedClient(srv.URL, 1*time.Second)
	vec, err := client.Embed(context.Background(), "giày chạy bộ")
	if err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if len(vec) != 3 {
		t.Fatalf("expected 3 dimensions, got %d", len(vec))
	}
	if vec[0] != 0.1 || vec[1] != 0.2 || vec[2] != 0.3 {
		t.Errorf("unexpected vector values: %+v", vec)
	}
}

func TestHTTPEmbedClient_ReadsTheRecordedModelserveAnswer(t *testing.T) {
	raw, err := os.ReadFile("../../../../ai/modelserve/tests/golden/embed_384.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var golden struct {
		Path     string          `json:"path"`
		Request  json.RawMessage `json:"request"`
		Status   int             `json:"status"`
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("decode golden: %v", err)
	}
	var request struct {
		Texts []string `json:"texts"`
	}
	var response struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := errors.Join(json.Unmarshal(golden.Request, &request), json.Unmarshal(golden.Response, &response)); err != nil {
		t.Fatalf("decode golden: %v", err)
	}

	var gotPath string
	var gotBody, wantBody any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(golden.Status)
		_, _ = w.Write(golden.Response)
	}))
	defer srv.Close()

	vectors, err := retrieval.NewHTTPEmbedClient(srv.URL, time.Second).EmbedBatch(t.Context(), request.Texts)
	if err != nil {
		t.Fatalf("EmbedBatch: %v", err)
	}
	if err := json.Unmarshal(golden.Request, &wantBody); err != nil {
		t.Fatalf("decode golden request: %v", err)
	}
	if gotPath != golden.Path || !reflect.DeepEqual(gotBody, wantBody) {
		t.Errorf("request = %s %v, want %s %v", gotPath, gotBody, golden.Path, wantBody)
	}
	if len(vectors) != 2 || len(vectors[0]) != 384 || len(vectors[1]) != 384 {
		t.Fatalf("got %d vectors, want 2 of dimension 384", len(vectors))
	}
	if !reflect.DeepEqual(vectors, response.Embeddings) || reflect.DeepEqual(vectors[0], vectors[1]) {
		t.Error("the vectors differ from the golden, or both are the same")
	}
}

func TestHTTPEmbedClient_OpenAIFormat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data": [{"embedding": [0.5, 0.6]}]}`))
	}))
	defer srv.Close()

	client := retrieval.NewHTTPEmbedClient(srv.URL, 1*time.Second)
	vec, err := client.Embed(context.Background(), "áo thun")
	if err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if len(vec) != 2 || vec[0] != 0.5 || vec[1] != 0.6 {
		t.Errorf("unexpected vector values: %+v", vec)
	}
}

func TestHTTPRerankClient_RerankSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rerank" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// Item at index 1 scored highest (0.95), index 0 scored lower (0.2)
		_, _ = w.Write([]byte(`{"results": [{"index": 1, "score": 0.95}, {"index": 0, "score": 0.2}]}`))
	}))
	defer srv.Close()

	client := retrieval.NewHTTPRerankClient(srv.URL, 1*time.Second)
	reordered, err := client.Rerank(context.Background(), "laptop", []retrieval.RerankDoc{{ID: "id-1", Text: "a"}, {ID: "id-2", Text: "b"}})
	if err != nil {
		t.Fatalf("Rerank error: %v", err)
	}
	if len(reordered) != 2 {
		t.Fatalf("expected 2 reordered items, got %d", len(reordered))
	}
	if reordered[0] != "id-2" || reordered[1] != "id-1" {
		t.Errorf("expected id-2 then id-1, got %+v", reordered)
	}
}

// TEI and the modelserve router return a bare list, and the request must carry
// candidate text, not listing IDs.
func TestHTTPRerankClient_BareListAndTexts(t *testing.T) {
	var gotTexts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string   `json:"query"`
			Texts []string `json:"texts"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotTexts = req.Texts
		_, _ = w.Write([]byte(`[{"index":2,"score":0.9},{"index":0,"score":0.5},{"index":1,"score":0.1}]`))
	}))
	defer srv.Close()

	client := retrieval.NewHTTPRerankClient(srv.URL, time.Second)
	got, err := client.Rerank(context.Background(), "laptop", []retrieval.RerankDoc{
		{ID: "id-a", Text: "Old phone\nscratched"},
		{ID: "id-b", Text: "Mouse\nwired"},
		{ID: "id-c", Text: "Gaming laptop\n16GB"},
	})
	if err != nil {
		t.Fatalf("Rerank error: %v", err)
	}
	if want := []string{"id-c", "id-a", "id-b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if want := []string{"Old phone\nscratched", "Mouse\nwired", "Gaming laptop\n16GB"}; !reflect.DeepEqual(gotTexts, want) {
		t.Errorf("texts sent = %v, want candidate text %v", gotTexts, want)
	}
}
