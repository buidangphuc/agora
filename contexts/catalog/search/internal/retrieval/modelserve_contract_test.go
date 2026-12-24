package retrieval_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
)

type recordedCall struct {
	Path     string          `json:"path"`
	Request  json.RawMessage `json:"request"`
	Response json.RawMessage `json:"response"`
}

func modelserveGolden(t *testing.T, name string) recordedCall {
	t.Helper()
	raw, err := os.ReadFile("../../../../ai/modelserve/tests/golden/search_client.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var calls map[string]recordedCall
	if err := json.Unmarshal(raw, &calls); err != nil {
		t.Fatalf("decode golden: %v", err)
	}
	return calls[name]
}

func decoded(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}
	return v
}

func replay(t *testing.T, call recordedCall) string {
	t.Helper()
	want := decoded(t, call.Request)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var got any
		if err := json.Unmarshal(body, &got); err != nil || r.URL.Path != call.Path || !reflect.DeepEqual(got, want) {
			t.Errorf("sent %s %s, recorded %s %s", r.URL.Path, body, call.Path, call.Request)
		}
		_, _ = w.Write(call.Response)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestEmbedClientSpeaksTheRecordedContractOfModelserve(t *testing.T) {
	url := replay(t, modelserveGolden(t, "embed"))

	got, err := retrieval.NewHTTPEmbedClient(url, 5*time.Second).EmbedBatch(context.Background(), []string{"áo thun nam", "giày chạy bộ"})
	if err != nil {
		t.Fatalf("EmbedBatch: %v", err)
	}
	if want := [][]float32{{0.5, -0.25, 0.125}, {0.25, 0.75, -0.5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("vectors = %v, want %v", got, want)
	}
}

func TestRerankClientSpeaksTheRecordedContractOfModelserve(t *testing.T) {
	url := replay(t, modelserveGolden(t, "rerank"))

	got, err := retrieval.NewHTTPRerankClient(url, 5*time.Second).Rerank(context.Background(), "giày chạy bộ", []retrieval.RerankDoc{
		{ID: "shirt", Text: "Áo thun nam"}, {ID: "shoe", Text: "Giày chạy bộ nữ"}, {ID: "socks", Text: "Tất chạy bộ"},
	})
	if err != nil {
		t.Fatalf("Rerank: %v", err)
	}
	if want := []string{"shoe", "socks", "shirt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}
