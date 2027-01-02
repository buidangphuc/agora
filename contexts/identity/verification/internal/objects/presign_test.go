package objects

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/config"
)

func clientAt(t *testing.T, cfg config.Storage, at time.Time) *Minio {
	t.Helper()
	m, err := NewMinio(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return at }
	return m
}

func TestPresignMatchesTheAWSDocumentationExample(t *testing.T) {
	body, err := os.ReadFile("testdata/fixtures/aws_presign_example.json")
	if err != nil {
		t.Fatal(err)
	}
	var ex struct {
		Endpoint       string    `json:"endpoint"`
		Region         string    `json:"region"`
		AccessKey      string    `json:"access_key"`
		SecretKey      string    `json:"secret_key"`
		SignedAt       time.Time `json:"signed_at"`
		ExpiresSeconds int       `json:"expires_seconds"`
		Path           string    `json:"path"`
		Signature      string    `json:"signature"`
	}
	if err := json.Unmarshal(body, &ex); err != nil {
		t.Fatal(err)
	}
	m := clientAt(t, config.Storage{
		Endpoint: ex.Endpoint, Bucket: "examplebucket", Region: ex.Region, AccessKey: ex.AccessKey, SecretKey: ex.SecretKey,
	}, ex.SignedAt)
	u, err := url.Parse(m.presign("https", m.host, http.MethodGet, ex.Path, nil, nil, time.Duration(ex.ExpiresSeconds)*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("X-Amz-Signature"); got != ex.Signature {
		t.Errorf("signature = %s, want %s", got, ex.Signature)
	}
}

func TestPresignedURLIsSignedForThePublicHost(t *testing.T) {
	at := time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC)
	direct := config.Storage{Endpoint: "http://localhost:39000", Bucket: "kyc-documents", AccessKey: "test-access", SecretKey: "test-secret"}
	split := direct
	split.Endpoint, split.PublicEndpoint = "minio:9000", "http://localhost:39000"
	urls := func(cfg config.Storage) (string, string) {
		m := clientAt(t, cfg, at)
		put, putErr := m.PresignPut(context.Background(), "kyc/u-1/abc", "image/jpeg", 10, 15*time.Minute)
		get, getErr := m.PresignGet(context.Background(), "kyc/u-1/abc", 5*time.Minute)
		if putErr != nil || getErr != nil {
			t.Fatalf("presign: %v, %v", putErr, getErr)
		}
		return put, get
	}
	wantPut, wantGet := urls(direct)
	put, get := urls(split)
	if put != wantPut {
		t.Errorf("PUT URL = %s, want %s", put, wantPut)
	}
	if get != wantGet {
		t.Errorf("GET URL = %s, want %s", get, wantGet)
	}
}

func TestPresignedPutBindsSizeAndContentType(t *testing.T) {
	m := clientAt(t, config.Storage{Endpoint: "localhost:9000", Bucket: "kyc-documents", AccessKey: "test-access", SecretKey: "test-secret"},
		time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC))
	seen := map[string]string{}
	for name, upload := range map[string]struct {
		contentType string
		size        int64
	}{
		"base":               {"image/jpeg", 10},
		"other size":         {"image/jpeg", 11},
		"other content type": {"image/png", 10},
	} {
		raw, err := m.PresignPut(context.Background(), "kyc/u-1/abc", upload.contentType, upload.size, 15*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if other, dup := seen[raw]; dup {
			t.Errorf("%q and %q get the same signed URL", name, other)
		}
		seen[raw] = name
	}
}

func TestPresignedGetForbidsStoringTheFile(t *testing.T) {
	m := clientAt(t, config.Storage{Endpoint: "http://localhost:39000", Bucket: "kyc-documents", AccessKey: "test-access", SecretKey: "test-secret"}, time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC))
	raw, err := m.PresignGet(context.Background(), "kyc/u/doc", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("response-cache-control"); got != "no-store" {
		t.Errorf("response-cache-control = %q, want no-store", got)
	}
}
