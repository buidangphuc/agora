package objects

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/config"
)

type requestRecorder struct{ last *url.URL }

func (r *requestRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.last = req.URL
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
}

func TestEndpointSettingDecidesSchemeAndHost(t *testing.T) {
	const key = "/kyc-documents/kyc/u-1/abc"
	for name, tc := range map[string]struct {
		cfg             config.Storage
		service, public string
	}{
		"plain host":                      {config.Storage{Endpoint: "minio:9000"}, "http://minio:9000", "http://minio:9000"},
		"trailing slash":                  {config.Storage{Endpoint: "minio:9000/"}, "http://minio:9000", "http://minio:9000"},
		"TLS setting":                     {config.Storage{Endpoint: "s3.example.com", UseSSL: true}, "https://s3.example.com", "https://s3.example.com"},
		"explicit scheme wins":            {config.Storage{Endpoint: "http://minio:9000/", UseSSL: true}, "http://minio:9000", "http://minio:9000"},
		"public host inherits the scheme": {config.Storage{Endpoint: "s3.example.com", PublicEndpoint: "cdn.example.com", UseSSL: true}, "https://s3.example.com", "https://cdn.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.cfg.Bucket = "kyc-documents"
			m, err := NewMinio(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			rec := &requestRecorder{}
			m.http.Transport = rec
			if _, err := m.Stat(context.Background(), "kyc/u-1/abc"); err != nil {
				t.Fatal(err)
			}
			if got := rec.last.Scheme + "://" + rec.last.Host + rec.last.Path; got != tc.service+key {
				t.Errorf("service request = %s, want %s", got, tc.service+key)
			}
			signed, err := m.PresignPut(context.Background(), "kyc/u-1/abc", "image/jpeg", 10, time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if got, _, _ := strings.Cut(signed, "?"); got != tc.public+key {
				t.Errorf("signed URL = %s, want %s", got, tc.public+key)
			}
			if scope := rec.last.Query().Get("X-Amz-Credential"); !strings.Contains(scope, "/us-east-1/s3/") {
				t.Errorf("credential scope = %s, want the default region us-east-1", scope)
			}
		})
	}
}

func TestUnusableStorageSettingsAreRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		cfg  config.Storage
		want string
	}{
		"blank endpoint":        {config.Storage{Endpoint: "  ", Bucket: "kyc-documents"}, "endpoint and bucket are required"},
		"empty bucket":          {config.Storage{Endpoint: "minio:9000"}, "endpoint and bucket are required"},
		"invalid endpoint":      {config.Storage{Endpoint: "http://bad host", Bucket: "kyc-documents"}, "storage endpoint:"},
		"invalid public target": {config.Storage{Endpoint: "minio:9000", PublicEndpoint: "http://bad host", Bucket: "kyc-documents"}, "storage public endpoint:"},
	} {
		if m, err := NewMinio(tc.cfg); err == nil || !strings.Contains(err.Error(), tc.want) || m != nil {
			t.Errorf("%s: NewMinio = %v, %v; want an error with %q", name, m, err, tc.want)
		}
	}
}
