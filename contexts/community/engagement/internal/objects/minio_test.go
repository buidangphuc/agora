package objects_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/config"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
)

func TestSignedAndPublicAddressesNameTheBucketAndThePublicHost(t *testing.T) {
	m, err := objects.NewMinio(config.Storage{Endpoint: "minio:9000", PublicEndpoint: "https://storage.example.test", AccessKey: "k", SecretKey: "s"}, "dispute-evidence")
	if err != nil {
		t.Fatal(err)
	}
	put, err := m.PresignPut(context.Background(), "a.jpg", "image/jpeg", 10, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	get, err := m.PresignGet(context.Background(), "a.jpg", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	const base = "https://storage.example.test/dispute-evidence/a.jpg"
	if !strings.HasPrefix(put, base+"?") || !strings.Contains(put, "X-Amz-SignedHeaders=content-length%3Bcontent-type%3Bhost%3Bif-none-match") {
		t.Errorf("put = %q", put)
	}
	if !strings.HasPrefix(get, base+"?") || !strings.Contains(get, "X-Amz-Expires=300") || !strings.Contains(get, "X-Amz-Signature=") {
		t.Errorf("get = %q", get)
	}
	if m.PublicURL("a.jpg") != base {
		t.Errorf("public = %q", m.PublicURL("a.jpg"))
	}
}

func TestStatAndDeleteReadTheStoreAnswer(t *testing.T) {
	deleted := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete:
			deleted = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/gone.jpg"):
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Length", strconv.Itoa(7))
		}
	}))
	defer srv.Close()
	m, err := objects.NewMinio(config.Storage{Endpoint: srv.URL, AccessKey: "k", SecretKey: "s"}, "review-pictures")
	if err != nil {
		t.Fatal(err)
	}
	info, err := m.Stat(context.Background(), "a.png")
	if err != nil || info.Size != 7 || info.ContentType != "image/png" {
		t.Errorf("stat = %+v, %v", info, err)
	}
	if _, err := m.Stat(context.Background(), "gone.jpg"); !errors.Is(err, objects.ErrNotFound) {
		t.Errorf("missing = %v", err)
	}
	if err := m.Delete(context.Background(), "a.png"); err != nil || deleted != "/review-pictures/a.png" {
		t.Errorf("delete %q: %v", deleted, err)
	}
}
