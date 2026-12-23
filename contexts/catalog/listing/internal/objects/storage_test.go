package objects_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/objects"
)

func TestPublicBaseUsesConfiguredBaseWithoutTrailingSlash(t *testing.T) {
	got := objects.PublicBase(config.Storage{PublicBaseURL: "https://cdn.example/media/", Endpoint: "minio:9000", Bucket: "b"})
	if got != "https://cdn.example/media" {
		t.Fatalf("PublicBase = %q", got)
	}
}

func TestPublicBaseFallsBackToSchemeEndpointBucket(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Storage
		want string
	}{
		{"plain http", config.Storage{Endpoint: "minio:9000", Bucket: "b"}, "http://minio:9000/b"},
		{"ssl", config.Storage{Endpoint: "minio:9000", Bucket: "b", UseSSL: true}, "https://minio:9000/b"},
		{"endpoint with scheme and slash", config.Storage{Endpoint: "http://minio:9000/", Bucket: "b"}, "http://minio:9000/b"},
	}
	for _, c := range cases {
		if got := objects.PublicBase(c.cfg); got != c.want {
			t.Errorf("%s: PublicBase = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPublicBaseMatchesPresignedPublicURL(t *testing.T) {
	cfgs := []config.Storage{
		{Endpoint: "minio:9000", Bucket: "b", AccessKey: "k", SecretKey: "s", PublicBaseURL: "http://localhost:9000/b/"},
		{Endpoint: "minio:9000", Bucket: "b", AccessKey: "k", SecretKey: "s"},
		{Endpoint: "https://s3.example:443", Bucket: "b", AccessKey: "k", SecretKey: "s", UseSSL: true},
	}
	for _, cfg := range cfgs {
		_, _, pub, err := objects.NewS3Storage(cfg).GetPresignedUploadURL(context.Background(), "image/png", "a.png")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(pub, objects.PublicBase(cfg)+"/") {
			t.Errorf("public url %q not under PublicBase %q", pub, objects.PublicBase(cfg))
		}
	}
}

func signCfg() config.Storage {
	return config.Storage{Endpoint: "minio:9000", Bucket: "b", AccessKey: "k", SecretKey: "s", Region: "us-east-1"}
}

func hm(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func expectedSignature(t *testing.T, cfg config.Storage, rawURL, contentType string) (got, want string) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	got = q.Get("X-Amz-Signature")
	q.Del("X-Amz-Signature")
	amzDate := q.Get("X-Amz-Date")
	dateStamp := amzDate[:8]
	canonical := fmt.Sprintf("PUT\n%s\n%s\ncontent-type:%s\nhost:%s\n\ncontent-type;host\nUNSIGNED-PAYLOAD", u.Path, q.Encode(), contentType, u.Host)
	sum := sha256.Sum256([]byte(canonical))
	toSign := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s/%s/s3/aws4_request\n%s", amzDate, dateStamp, cfg.Region, hex.EncodeToString(sum[:]))
	key := hm(hm(hm(hm([]byte("AWS4"+cfg.SecretKey), []byte(dateStamp)), []byte(cfg.Region)), []byte("s3")), []byte("aws4_request"))
	return got, hex.EncodeToString(hm(key, []byte(toSign)))
}

// Scenario: An allowed content type gets a URL that binds it
func TestPresignedUploadSignsContentType(t *testing.T) {
	cfg := signCfg()
	uploadURL, key, _, err := objects.NewS3Storage(cfg).GetPresignedUploadURL(context.Background(), "image/png", "a.png")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(key, ".png") {
		t.Fatalf("key = %q, want .png suffix", key)
	}
	u, _ := url.Parse(uploadURL)
	if got := u.Query().Get("X-Amz-SignedHeaders"); got != "content-type;host" {
		t.Fatalf("SignedHeaders = %q, want content-type;host", got)
	}
	got, want := expectedSignature(t, cfg, uploadURL, "image/png")
	if got != want {
		t.Fatalf("signature does not bind content-type image/png")
	}
	if got, other := expectedSignature(t, cfg, uploadURL, "text/html"); got == other {
		t.Fatal("signature also verifies for text/html")
	}
}

// Scenario: The filename extension cannot choose the stored type
func TestPresignedUploadIgnoresClientExtension(t *testing.T) {
	_, key, pub, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), "image/png", "x.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(key, ".png") || strings.Contains(key, "html") || !strings.HasSuffix(pub, ".png") {
		t.Fatalf("key = %q public = %q, want .png", key, pub)
	}
}

// Scenario: Every allowed type is accepted
func TestPresignedUploadAllowListExtensions(t *testing.T) {
	want := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}
	for ct, ext := range want {
		_, key, _, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), ct, "")
		if err != nil || !strings.HasSuffix(key, ext) {
			t.Fatalf("%s: key = %q err = %v, want suffix %s", ct, key, err, ext)
		}
	}
	for _, ct := range []string{"image/svg+xml", "text/html", "", "image/jpg", "IMAGE/PNG "} {
		url, _, _, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), ct, "a.png")
		if !errors.Is(err, objects.ErrContentTypeNotAllowed) || url != "" {
			t.Fatalf("%q: url = %q err = %v, want ErrContentTypeNotAllowed", ct, url, err)
		}
	}
}
