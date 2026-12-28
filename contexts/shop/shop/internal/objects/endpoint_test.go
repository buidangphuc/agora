package objects

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
)

func TestSignedAndPublicAddressesUseThePublicEndpoint(t *testing.T) {
	m, err := NewMinio(config.Storage{Endpoint: "minio:9000", PublicEndpoint: "https://cdn.example.com", Bucket: "shop-images", AccessKey: "a", SecretKey: "b"})
	if err != nil {
		t.Fatal(err)
	}
	signed, err := m.PresignPut(context.Background(), "s-1/a.png", "image/png", 10, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	address, query, _ := strings.Cut(signed, "?")
	if address != "https://cdn.example.com/shop-images/s-1/a.png" || !strings.Contains(query, "X-Amz-SignedHeaders=content-length%3Bcontent-type%3Bhost") {
		t.Errorf("signed = %s", signed)
	}
	if got := m.PublicURL("s-1/a.png"); got != "https://cdn.example.com/shop-images/s-1/a.png" {
		t.Errorf("PublicURL = %s", got)
	}
	if got := m.PublicURL(""); got != "" {
		t.Errorf("PublicURL of no key = %s", got)
	}
}

func TestDeletePrefixUsesTheInternalEndpoint(t *testing.T) {
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Query().Get("prefix") == "s-1/":
			_, _ = w.Write([]byte(`<ListBucketResult><Contents><Key>s-1/a.png</Key></Contents><Contents><Key>s-1/b.png</Key></Contents></ListBucketResult>`))
		case r.Method == http.MethodDelete:
			deleted = append(deleted, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)
	m, err := NewMinio(config.Storage{Endpoint: srv.URL, PublicEndpoint: "http://unreachable.invalid", Bucket: "shop-images"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.DeletePrefix(context.Background(), "s-1/"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/shop-images/s-1/a.png", "/shop-images/s-1/b.png"}; !slices.Equal(deleted, want) {
		t.Errorf("deleted = %v, want %v", deleted, want)
	}
	if err := m.DeletePrefix(context.Background(), "s-2/"); err == nil {
		t.Error("a failed listing is reported")
	}
}

func TestAStorageErrorCarriesNoSignature(t *testing.T) {
	// scenario: Shop erasure: Storage errors name no object
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	half := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`<ListBucketResult><Contents><Key>s-1/a.png</Key></Contents></ListBucketResult>`))
			return
		}
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(half.Close)
	refusing := func(method string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == method {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`<ListBucketResult><Contents><Key>s-1/a.png</Key></Contents></ListBucketResult>`))
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	for name, endpoint := range map[string]string{"listing": down.URL, "delete": half.URL,
		"listing refused": refusing(http.MethodGet), "delete refused": refusing(http.MethodDelete)} {
		m, err := NewMinio(config.Storage{Endpoint: endpoint, Bucket: "shop-images", AccessKey: "key-id", SecretKey: "b"})
		if err != nil {
			t.Fatal(err)
		}
		err = m.DeletePrefix(context.Background(), "s-1/")
		if err == nil {
			t.Fatalf("%s: a failed request is reported", name)
		}
		if msg := err.Error(); strings.Contains(msg, "X-Amz") || strings.Contains(msg, "key-id") || !strings.Contains(msg, "shop-images") || strings.Contains(msg, "s-1") || strings.Contains(msg, "a.png") {
			t.Errorf("%s: error = %s", name, msg)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := m.DeletePrefix(ctx, "s-1/"); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: cancelled = %v", name, err)
		}
	}
}
