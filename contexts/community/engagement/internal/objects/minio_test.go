package objects_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	u, err := url.Parse(get)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("response-cache-control"); got != "no-store" {
		t.Errorf("response-cache-control = %q, want no-store", got)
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

func TestCopyAsksTheStoreToCopyFromTheOtherBucket(t *testing.T) {
	var method, path, source, signed string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, source, signed = r.Method, r.URL.Path, r.Header.Get("X-Amz-Copy-Source"), r.URL.Query().Get("X-Amz-SignedHeaders")
		switch {
		case strings.HasSuffix(r.URL.Path, "/gone.jpg"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<Error><Code>NoSuchKey</Code></Error>"))
		case strings.HasSuffix(r.URL.Path, "/nowhere.jpg"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("<Error><Code>NoSuchBucket</Code></Error>"))
		case strings.HasSuffix(r.URL.Path, "/broken.jpg"):
			_, _ = w.Write([]byte("<Error><Code>InternalError</Code></Error>"))
		default:
			_, _ = w.Write([]byte("<CopyObjectResult><ETag>x</ETag></CopyObjectResult>"))
		}
	}))
	defer srv.Close()
	cfg := config.Storage{Endpoint: srv.URL, AccessKey: "k", SecretKey: "s"}
	from, err := objects.NewMinio(cfg, "review-pictures")
	if err != nil {
		t.Fatal(err)
	}
	to, err := objects.NewMinio(cfg, "hidden-pictures")
	if err != nil {
		t.Fatal(err)
	}
	if err := to.Copy(context.Background(), from, "a.png"); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPut || path != "/hidden-pictures/a.png" || source != "/review-pictures/a.png" {
		t.Errorf("%s %s from %q", method, path, source)
	}
	if signed != "host;x-amz-copy-source" {
		t.Errorf("signed headers = %q", signed)
	}
	if err := to.Copy(context.Background(), from, "gone.jpg"); !errors.Is(err, objects.ErrNotFound) {
		t.Errorf("missing source = %v", err)
	}
	if err := to.Copy(context.Background(), from, "nowhere.jpg"); err == nil || errors.Is(err, objects.ErrNotFound) {
		t.Errorf("missing bucket = %v", err)
	}
	if err := to.Copy(context.Background(), from, "broken.jpg"); err == nil || strings.Contains(err.Error(), "X-Amz") {
		t.Errorf("an error in a 200 answer = %v", err)
	}
}
