package objects

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
)

type Minio struct {
	cfg          config.Storage
	host         string
	scheme       string
	publicHost   string
	publicScheme string
	http         *http.Client
	now          func() time.Time
}

func NewMinio(cfg config.Storage) (*Minio, error) {
	if strings.TrimSpace(cfg.Endpoint) == "" || strings.TrimSpace(cfg.Bucket) == "" {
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
		cfg: cfg, host: host, scheme: scheme, publicHost: publicHost, publicScheme: publicScheme,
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
	return m.presign(m.publicScheme, m.publicHost, http.MethodPut, "/"+m.cfg.Bucket+"/"+escapeKey(key), nil, map[string]string{
		"content-length": strconv.FormatInt(size, 10),
		"content-type":   contentType,
	}, ttl), nil
}

func (m *Minio) PublicURL(key string) string {
	if key == "" {
		return ""
	}
	return m.publicScheme + "://" + m.publicHost + "/" + m.cfg.Bucket + "/" + escapeKey(key)
}

func (m *Minio) delete(ctx context.Context, key string) error {
	resp, err := m.do(ctx, http.MethodDelete, "/"+m.cfg.Bucket+"/"+escapeKey(key), nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("delete object in %s: status %d", m.cfg.Bucket, resp.StatusCode)
	}
	return nil
}

type listResult struct {
	Keys      []string `xml:"Contents>Key"`
	Truncated bool     `xml:"IsTruncated"`
	NextToken string   `xml:"NextContinuationToken"`
}

func (m *Minio) DeletePrefix(ctx context.Context, prefix string) error {
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		resp, err := m.do(ctx, http.MethodGet, "/"+m.cfg.Bucket, q)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return err
		}
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("list %s: status %d", m.cfg.Bucket, resp.StatusCode)
		}
		var res listResult
		if err := xml.Unmarshal(body, &res); err != nil {
			return fmt.Errorf("list %s: %w", m.cfg.Bucket, err)
		}
		for _, k := range res.Keys {
			if err := m.delete(ctx, k); err != nil {
				return err
			}
		}
		if !res.Truncated || res.NextToken == "" {
			return nil
		}
		token = res.NextToken
	}
}

func (m *Minio) do(ctx context.Context, method, path string, q url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, m.presign(m.scheme, m.host, method, path, q, nil, time.Minute), nil)
	if err != nil {
		return nil, unsigned(method, m.cfg.Bucket, err)
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, unsigned(method, m.cfg.Bucket, err)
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
