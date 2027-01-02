package objects

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/config"
)

type Minio struct {
	cfg          config.Storage
	bucket       string
	host         string
	scheme       string
	publicHost   string
	publicScheme string
	http         *http.Client
	now          func() time.Time
}

func NewMinio(cfg config.Storage, bucket string) (*Minio, error) {
	if strings.TrimSpace(cfg.Endpoint) == "" || strings.TrimSpace(bucket) == "" {
		return nil, errors.New("storage endpoint and bucket are required")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	scheme := "http"
	if cfg.UseSSL {
		scheme = "https"
	}
	host, scheme, err := splitEndpoint(cfg.Endpoint, scheme)
	if err != nil {
		return nil, fmt.Errorf("storage endpoint: %w", err)
	}
	publicHost, publicScheme := host, scheme
	if strings.TrimSpace(cfg.PublicEndpoint) != "" {
		publicHost, publicScheme, err = splitEndpoint(cfg.PublicEndpoint, scheme)
		if err != nil {
			return nil, fmt.Errorf("storage public endpoint: %w", err)
		}
	}
	return &Minio{
		cfg: cfg, bucket: bucket, host: host, scheme: scheme, publicHost: publicHost, publicScheme: publicScheme,
		http: &http.Client{Timeout: 30 * time.Second}, now: time.Now,
	}, nil
}

func splitEndpoint(endpoint, scheme string) (string, string, error) {
	host := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if !strings.Contains(host, "://") {
		return host, scheme, nil
	}
	u, err := url.Parse(host)
	if err != nil {
		return "", "", err
	}
	return u.Host, u.Scheme, nil
}

func (m *Minio) PresignPut(_ context.Context, key, contentType string, size int64, ttl time.Duration) (string, error) {
	return m.presign(m.publicScheme, m.publicHost, http.MethodPut, "/"+m.bucket+"/"+escapeKey(key), nil, map[string]string{
		"content-length": strconv.FormatInt(size, 10),
		"content-type":   contentType,
		"if-none-match":  "*",
	}, ttl), nil
}

func (m *Minio) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	noStore := url.Values{"response-cache-control": {"no-store"}}
	return m.presign(m.publicScheme, m.publicHost, http.MethodGet, "/"+m.bucket+"/"+escapeKey(key), noStore, nil, ttl), nil
}

func (m *Minio) PublicURL(key string) string {
	return m.publicScheme + "://" + m.publicHost + "/" + m.bucket + "/" + escapeKey(key)
}

func (m *Minio) Stat(ctx context.Context, key string) (Info, error) {
	resp, err := m.do(ctx, http.MethodHead, "/"+m.bucket+"/"+escapeKey(key), nil)
	if err != nil {
		return Info{}, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Info{}, ErrNotFound
	case resp.StatusCode/100 != 2:
		return Info{}, fmt.Errorf("stat object in %s: status %d", m.bucket, resp.StatusCode)
	}
	return Info{Size: resp.ContentLength, ContentType: resp.Header.Get("Content-Type")}, nil
}

func (m *Minio) Delete(ctx context.Context, key string) error {
	resp, err := m.do(ctx, http.MethodDelete, "/"+m.bucket+"/"+escapeKey(key), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("delete object in %s: status %d", m.bucket, resp.StatusCode)
	}
	return nil
}

func (m *Minio) Name() string { return m.bucket }

func (m *Minio) Copy(ctx context.Context, from Store, key string) error {
	resp, err := m.do(ctx, http.MethodPut, "/"+m.bucket+"/"+escapeKey(key), map[string]string{
		"x-amz-copy-source": "/" + from.Name() + "/" + escapeKey(key),
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return fmt.Errorf("copy object into %s: %w", m.bucket, err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound && bytes.Contains(body, []byte("<Code>NoSuchKey</Code>")):
		return ErrNotFound
	case resp.StatusCode/100 != 2:
		return fmt.Errorf("copy object into %s: status %d", m.bucket, resp.StatusCode)
	}
	if !bytes.Contains(body, []byte("<CopyObjectResult")) {
		return fmt.Errorf("copy object into %s: no result in the answer", m.bucket)
	}
	return nil
}

func (m *Minio) do(ctx context.Context, method, path string, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, m.presign(m.scheme, m.host, method, path, nil, headers, time.Minute), nil)
	if err != nil {
		return nil, unsigned(method, m.bucket, err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, unsigned(method, m.bucket, err)
	}
	return resp, nil
}

func unsigned(method, bucket string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("%s %s: %w", method, bucket, err)
}

func (m *Minio) presign(scheme, host, method, path string, extra url.Values, headers map[string]string, ttl time.Duration) string {
	now := m.now().UTC()
	date := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")

	names := []string{"host"}
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	signed := strings.Join(names, ";")

	query := url.Values{}
	for k, v := range extra {
		query[k] = v
	}
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", fmt.Sprintf("%s/%s/%s/s3/aws4_request", m.cfg.AccessKey, date, m.cfg.Region))
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", strconv.Itoa(int(ttl.Seconds())))
	query.Set("X-Amz-SignedHeaders", signed)
	canonicalQuery := strings.ReplaceAll(query.Encode(), "+", "%20")

	var ch strings.Builder
	for _, n := range names {
		v := host
		if n != "host" {
			v = headers[n]
		}
		ch.WriteString(n + ":" + strings.TrimSpace(v) + "\n")
	}
	canonical := strings.Join([]string{method, path, canonicalQuery, ch.String(), signed, "UNSIGNED-PAYLOAD"}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", date, m.cfg.Region)
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonical))

	k := hmacSHA256([]byte("AWS4"+m.cfg.SecretKey), []byte(date))
	k = hmacSHA256(k, []byte(m.cfg.Region))
	k = hmacSHA256(k, []byte("s3"))
	k = hmacSHA256(k, []byte("aws4_request"))
	sig := hex.EncodeToString(hmacSHA256(k, []byte(toSign)))

	return fmt.Sprintf("%s://%s%s?%s&X-Amz-Signature=%s", scheme, host, path, canonicalQuery, sig)
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func sha256Hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

var _ Store = (*Minio)(nil)
