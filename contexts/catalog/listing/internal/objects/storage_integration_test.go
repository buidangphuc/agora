package objects_test

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/objects"
)

const (
	minioImage = "cgr.dev/chainguard/minio:latest@sha256:cee9a8e35885e93f14b3cb32960e5017aff74e2adfb52ba87c65003b0163886b"
	minioUser  = "minioadmin"
	bucket     = "listing-images"
)

func startStorage(t *testing.T) *objects.S3Storage {
	t.Helper()
	testkit.RequireDocker(t)
	ctr, err := testcontainers.GenericContainer(t.Context(), testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        minioImage,
			Cmd:          []string{"server", "/data"},
			ExposedPorts: []string{"9000/tcp"},
			Env:          map[string]string{"MINIO_ROOT_USER": minioUser, "MINIO_ROOT_PASSWORD": minioUser},
			WaitingFor:   wait.ForHTTP("/minio/health/ready").WithPort("9000/tcp").WithStartupTimeout(90 * time.Second),
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start object storage: %v", err)
	}
	for _, args := range [][]string{
		{"mc", "alias", "set", "local", "http://localhost:9000", minioUser, minioUser},
		{"mc", "mb", "--ignore-existing", "local/" + bucket},
		{"mc", "anonymous", "set", "download", "local/" + bucket},
	} {
		testkit.Eventually(t, 30*time.Second, func() bool {
			code, _, err := ctr.Exec(t.Context(), args)
			return err == nil && code == 0
		})
	}
	endpoint, err := ctr.PortEndpoint(t.Context(), "9000/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	return objects.NewS3Storage(config.Storage{
		Endpoint: endpoint, Bucket: bucket, AccessKey: minioUser, SecretKey: minioUser, Region: "us-east-1",
	})
}

func send(t *testing.T, method, url, contentType string, body []byte) (*http.Response, []byte) {
	t.Helper()
	return sendBody(t, method, url, contentType, bytes.NewReader(body))
}

func sendBody(t *testing.T, method, url, contentType string, body io.Reader) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, got
}

func TestStorageRefusesAnotherContentType(t *testing.T) {
	page := []byte("<script>alert(1)</script>")
	upload, _, public, err := startStorage(t).GetPresignedUploadURL(t.Context(), "image/png", "a.png", int64(len(page)))
	if err != nil {
		t.Fatal(err)
	}

	res, body := send(t, http.MethodPut, upload, "text/html", page)

	if res.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "SignatureDoesNotMatch") {
		t.Fatalf("PUT as text/html = %d %s, want 403 SignatureDoesNotMatch", res.StatusCode, body)
	}
	if res, _ := send(t, http.MethodGet, public, "", nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET of the refused object = %d, want 404", res.StatusCode)
	}
}

func TestStorageRefusesAnotherLength(t *testing.T) {
	image := []byte("\x89PNG\r\n\x1a\nproduct")
	upload, _, public, err := startStorage(t).GetPresignedUploadURL(t.Context(), "image/png", "a.png", int64(len(image)))
	if err != nil {
		t.Fatal(err)
	}

	bodies := map[string]io.Reader{
		"one byte longer":  bytes.NewReader(append(bytes.Clone(image), 'x')),
		"one byte shorter": bytes.NewReader(image[:len(image)-1]),
		"without a length": io.MultiReader(bytes.NewReader(image), bytes.NewReader(make([]byte, 1<<20))),
	}
	for name, body := range bodies {
		if res, got := sendBody(t, http.MethodPut, upload, "image/png", body); res.StatusCode/100 != 4 {
			t.Errorf("PUT %s = %d %s, want a refusal", name, res.StatusCode, got)
		}
		if res, _ := send(t, http.MethodGet, public, "", nil); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET after a PUT %s = %d, want 404", name, res.StatusCode)
		}
	}

	if res, got := send(t, http.MethodPut, upload, "image/png", image); res.StatusCode != http.StatusOK {
		t.Fatalf("PUT of the announced length = %d %s, want 200", res.StatusCode, got)
	}
}

func TestUploadedImageIsPubliclyReadable(t *testing.T) {
	image := []byte("\x89PNG\r\n\x1a\nbanner")
	upload, _, public, err := startStorage(t).GetPresignedUploadURL(t.Context(), "image/png", "a.png", int64(len(image)))
	if err != nil {
		t.Fatal(err)
	}

	if res, body := send(t, http.MethodPut, upload, "image/png", image); res.StatusCode != http.StatusOK {
		t.Fatalf("PUT as image/png = %d %s, want 200", res.StatusCode, body)
	}

	res, got := send(t, http.MethodGet, public, "", nil)
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, image) || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("public GET = %d %s %q, want 200 image/png with the uploaded bytes", res.StatusCode, res.Header.Get("Content-Type"), got)
	}
}
