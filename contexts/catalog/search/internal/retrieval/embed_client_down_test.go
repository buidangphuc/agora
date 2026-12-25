package retrieval_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
)

func TestHTTPEmbedClient_ServerDownIsAnError(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"embeddings":[[0.1,0.2]]}`))
	}))
	t.Cleanup(unavailable.Close)

	for name, url := range map[string]string{"refused connection": closed.URL, "503 answer": unavailable.URL} {
		t.Run(name, func(t *testing.T) {
			vec, err := retrieval.NewHTTPEmbedClient(url, time.Second).Embed(t.Context(), "ao thun")
			if err == nil || vec != nil {
				t.Fatalf("Embed = %v, %v; want no vector and an error", vec, err)
			}
		})
	}
}
