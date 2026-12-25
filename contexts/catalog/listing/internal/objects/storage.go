package objects

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
)

const maxImageBytes = 10 << 20

var (
	ErrContentTypeNotAllowed = errors.New("content type not allowed")
	ErrImageSizeInvalid      = errors.New("size_bytes must be between 1 and 10485760")
)

var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// StorageClient provides presigned upload URLs and public access URLs for product media.
type StorageClient interface {
	GetPresignedUploadURL(ctx context.Context, contentType, filename string, size int64) (uploadURL, imageKey, publicURL string, err error)
}

// S3Storage generates standard S3 SigV4 presigned PUT URLs compatible with MinIO and AWS S3.
type S3Storage struct {
	cfg config.Storage
}

// NewS3Storage creates a new S3Storage instance from configuration.
func NewS3Storage(cfg config.Storage) *S3Storage {
	return &S3Storage{cfg: cfg}
}

// PublicBase returns the URL prefix (no trailing slash) under which uploaded
// objects are publicly served.
func PublicBase(cfg config.Storage) string {
	if base := strings.TrimRight(cfg.PublicBaseURL, "/"); base != "" {
		return base
	}
	scheme := "http"
	if cfg.UseSSL {
		scheme = "https"
	}
	host := strings.TrimRight(cfg.Endpoint, "/")
	if strings.Contains(host, "://") {
		if u, err := url.Parse(host); err == nil {
			host = u.Host
		}
	}
	return fmt.Sprintf("%s://%s/%s", scheme, host, cfg.Bucket)
}

// GetPresignedUploadURL generates a presigned S3 PUT URL valid for 15 minutes.
func (s *S3Storage) GetPresignedUploadURL(
	_ context.Context,
	contentType, _ string,
	size int64,
) (uploadURL, imageKey, publicURL string, err error) {
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		return "", "", "", ErrContentTypeNotAllowed
	}
	if size < 1 || size > maxImageBytes {
		return "", "", "", ErrImageSizeInvalid
	}
	imageKey = fmt.Sprintf("%s%s", uuid.New().String(), ext)

	scheme := "http"
	if s.cfg.UseSSL {
		scheme = "https"
	}
	endpoint := strings.TrimRight(s.cfg.Endpoint, "/")
	bucket := s.cfg.Bucket
	region := s.cfg.Region
	if region == "" {
		region = "us-east-1"
	}

	now := time.Now().UTC()
	dateStamp := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	expires := 900 // 15 minutes

	host := endpoint
	if strings.Contains(host, "://") {
		u, err := url.Parse(host)
		if err == nil {
			host = u.Host
		}
	}

	canonicalURI := fmt.Sprintf("/%s/%s", bucket, imageKey)
	credential := fmt.Sprintf("%s/%s/%s/s3/aws4_request", s.cfg.AccessKey, dateStamp, region)

	query := url.Values{}
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", credential)
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", fmt.Sprintf("%d", expires))
	signedHeaders := "content-length;content-type;host"
	query.Set("X-Amz-SignedHeaders", signedHeaders)

	canonicalQuery := query.Encode()

	canonicalHeaders := fmt.Sprintf("content-length:%d\ncontent-type:%s\nhost:%s\n", size, contentType, host)
	payloadHash := "UNSIGNED-PAYLOAD"

	canonicalRequest := fmt.Sprintf(
		"PUT\n%s\n%s\n%s\n%s\n%s",
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	)

	canonicalRequestHash := sha256Hex([]byte(canonicalRequest))

	stringToSign := fmt.Sprintf(
		"AWS4-HMAC-SHA256\n%s\n%s/%s/s3/aws4_request\n%s",
		amzDate,
		dateStamp,
		region,
		canonicalRequestHash,
	)

	signingKey := getSignatureKey(s.cfg.SecretKey, dateStamp, region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	query.Set("X-Amz-Signature", signature)

	uploadURL = fmt.Sprintf("%s://%s%s?%s", scheme, host, canonicalURI, query.Encode())

	publicBase := strings.TrimRight(s.cfg.PublicBaseURL, "/")
	if publicBase != "" {
		publicURL = fmt.Sprintf("%s/%s", publicBase, imageKey)
	} else {
		publicURL = fmt.Sprintf("%s://%s/%s/%s", scheme, host, bucket, imageKey)
	}

	return uploadURL, imageKey, publicURL, nil
}

func hmacSHA256(key []byte, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func sha256Hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func getSignatureKey(key, dateStamp, regionName, serviceName string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+key), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(regionName))
	kService := hmacSHA256(kRegion, []byte(serviceName))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	return kSigning
}
