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
		_, _, pub, err := objects.NewS3Storage(cfg).GetPresignedUploadURL(context.Background(), "image/png", "a.png", 1024)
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

func expectedSignature(t *testing.T, cfg config.Storage, rawURL, contentType string, size int64) (got, want string) {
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
	canonical := fmt.Sprintf("PUT\n%s\n%s\ncontent-length:%d\ncontent-type:%s\nhost:%s\n\ncontent-length;content-type;host\nUNSIGNED-PAYLOAD", u.Path, q.Encode(), size, contentType, u.Host)
	sum := sha256.Sum256([]byte(canonical))
	toSign := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s/%s/s3/aws4_request\n%s", amzDate, dateStamp, cfg.Region, hex.EncodeToString(sum[:]))
	key := hm(hm(hm(hm([]byte("AWS4"+cfg.SecretKey), []byte(dateStamp)), []byte(cfg.Region)), []byte("s3")), []byte("aws4_request"))
	return got, hex.EncodeToString(hm(key, []byte(toSign)))
}

// Scenario: An allowed content type gets a URL that binds it
func TestPresignedUploadSignsContentType(t *testing.T) {
	cfg := signCfg()
	uploadURL, key, _, err := objects.NewS3Storage(cfg).GetPresignedUploadURL(context.Background(), "image/png", "a.png", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(key, ".png") {
		t.Fatalf("key = %q, want .png suffix", key)
	}
	u, _ := url.Parse(uploadURL)
	if got := u.Query().Get("X-Amz-SignedHeaders"); got != "content-length;content-type;host" {
		t.Fatalf("SignedHeaders = %q, want content-length;content-type;host", got)
	}
	got, want := expectedSignature(t, cfg, uploadURL, "image/png", 1024)
	if got != want {
		t.Fatalf("signature does not bind content-type image/png")
	}
	if got, other := expectedSignature(t, cfg, uploadURL, "text/html", 1024); got == other {
		t.Fatal("signature also verifies for text/html")
	}
	for _, size := range []int64{1023, 1025} {
		if got, other := expectedSignature(t, cfg, uploadURL, "image/png", size); got == other {
			t.Fatalf("signature of 1024 bytes also verifies for %d", size)
		}
	}
}

func TestPresignedUploadSizeLimit(t *testing.T) {
	cases := map[int64]bool{-1: false, 0: false, 1: true, 10 * 1024 * 1024: true, 10*1024*1024 + 1: false}
	for size, allowed := range cases {
		uploadURL, _, _, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), "image/png", "a.png", size)
		if allowed && (err != nil || uploadURL == "") {
			t.Errorf("size %d: url = %q err = %v, want a url", size, uploadURL, err)
		}
		if !allowed && (!errors.Is(err, objects.ErrImageSizeInvalid) || uploadURL != "") {
			t.Errorf("size %d: url = %q err = %v, want ErrImageSizeInvalid", size, uploadURL, err)
		}
	}
}

// Scenario: The filename extension cannot choose the stored type
func TestPresignedUploadIgnoresClientExtension(t *testing.T) {
	_, key, pub, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), "image/png", "x.html", 1024)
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
		_, key, _, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), ct, "", 1024)
		if err != nil || !strings.HasSuffix(key, ext) {
			t.Fatalf("%s: key = %q err = %v, want suffix %s", ct, key, err, ext)
		}
	}
	for _, ct := range []string{"image/svg+xml", "text/html", "", "image/jpg", "IMAGE/PNG "} {
		url, _, _, err := objects.NewS3Storage(signCfg()).GetPresignedUploadURL(context.Background(), ct, "a.png", 1024)
		if !errors.Is(err, objects.ErrContentTypeNotAllowed) || url != "" {
			t.Fatalf("%q: url = %q err = %v, want ErrContentTypeNotAllowed", ct, url, err)
		}
	}
}
