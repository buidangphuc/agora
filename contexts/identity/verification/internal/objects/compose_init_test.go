package objects_test

import (
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/objects"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func startComposeStorage(t *testing.T) (*objects.Minio, string) {
	t.Helper()
	ctx := t.Context()
	compose, err := os.ReadFile("../../../../../infra/compose/services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	job := regexp.MustCompile(`(?s)\n  kyc-minio-init:\n    image: (\S+)\n.*?/bin/sh -c "\n(.*?)\n\s+"\n`).FindStringSubmatch(string(compose))
	if job == nil {
		t.Fatal("no kyc-minio-init job in infra/compose/services.yaml")
	}

	testkit.RequireDocker(t)
	run := func(req testcontainers.ContainerRequest) testcontainers.Container {
		t.Helper()
		ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
		testcontainers.CleanupContainer(t, ctr)
		if err != nil {
			t.Fatalf("start %s: %v", req.Image, err)
		}
		return ctr
	}
	net, err := network.New(ctx)
	testcontainers.CleanupNetwork(t, net)
	if err != nil {
		t.Fatalf("create network: %v", err)
	}
	minio := run(testcontainers.ContainerRequest{
		Image: minioImage, Cmd: []string{"server", "/data"}, ExposedPorts: []string{"9000/tcp"},
		Env: map[string]string{
			"MINIO_ROOT_USER": rootUser, "MINIO_ROOT_PASSWORD": rootPass,
			"MINIO_KMS_SECRET_KEY": "test-key:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))),
		},
		Networks: []string{net.Name}, NetworkAliases: map[string][]string{net.Name: {"minio"}},
		WaitingFor: wait.ForHTTP("/minio/health/ready").WithPort("9000/tcp").WithStartupTimeout(90 * time.Second),
	})
	script := strings.Join(strings.Fields(job[2]), " ")
	initJob := run(testcontainers.ContainerRequest{
		Image: job[1], Entrypoint: []string{"/bin/sh", "-c", script}, Env: map[string]string{"MC_CONFIG_DIR": "/tmp/.mc"},
		Networks: []string{net.Name}, WaitingFor: wait.ForExit().WithExitTimeout(60 * time.Second),
	})
	state, err := initJob.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.ExitCode != 0 {
		logs, _ := initJob.Logs(ctx)
		out, _ := io.ReadAll(logs)
		t.Fatalf("the init job exits with %d:\n%s", state.ExitCode, out)
	}

	endpoint, err := minio.PortEndpoint(ctx, "9000/tcp", "")
	if err != nil {
		t.Fatal(err)
	}
	m, err := objects.NewMinio(storageCfg(endpoint))
	if err != nil {
		t.Fatal(err)
	}
	return m, endpoint
}

func TestComposeInitMakesPrivateEncryptedBucket(t *testing.T) {
	ctx := t.Context()
	m, endpoint := startComposeStorage(t)
	const key, body = "kyc/u-1/front", "document"
	upload, err := m.PresignPut(ctx, key, "image/jpeg", int64(len(body)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if code := put(ctx, t, upload, "image/jpeg", []byte(body)); code != http.StatusOK {
		t.Fatalf("signed PUT = %d, want 200", code)
	}
	for _, path := range []string{"/" + key, "/?list-type=2"} {
		if code, _ := get(t, "http://"+endpoint+"/"+bucket+path); code != http.StatusForbidden {
			t.Errorf("unsigned GET %s = %d, want 403", path, code)
		}
	}
	signed, err := m.PresignGet(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(signed)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(got) != body {
		t.Fatalf("signed GET = %d %q, %v, want the document", resp.StatusCode, got, err)
	}
	if sse := resp.Header.Get("X-Amz-Server-Side-Encryption"); sse != "AES256" {
		t.Errorf("encryption of an object stored without a header = %q, want AES256", sse)
	}
}

func TestETagIsStableUntilTheEncryptedObjectIsReplaced(t *testing.T) {
	ctx := t.Context()
	m, _ := startComposeStorage(t)
	const key, first, second = "kyc/u-1/front", "document-1", "document-2"
	upload, err := m.PresignPut(ctx, key, "image/jpeg", int64(len(first)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if code := put(ctx, t, upload, "image/jpeg", []byte(first)); code != http.StatusOK {
		t.Fatalf("first PUT = %d, want 200", code)
	}
	submitted, err := m.Stat(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if submitted.ETag == "" {
		t.Fatal("the storage returned no ETag for an encrypted object")
	}
	signed, err := m.PresignGet(ctx, key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if code, _ := get(t, signed); code != http.StatusOK {
			t.Fatalf("signed GET = %d, want 200", code)
		}
		if again, err := m.Stat(ctx, key); err != nil || again != submitted {
			t.Fatalf("Stat of the unchanged object = %+v, %v, want %+v", again, err, submitted)
		}
	}

	if code := put(ctx, t, upload, "image/jpeg", []byte(second)); code != http.StatusOK {
		t.Fatalf("second PUT to the same URL = %d, want 200", code)
	}
	replaced, err := m.Stat(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Size != submitted.Size || replaced.ContentType != submitted.ContentType {
		t.Fatalf("replaced object = %+v, want the size and type of %+v", replaced, submitted)
	}
	if replaced.ETag == "" || replaced.ETag == submitted.ETag {
		t.Fatalf("ETag after the replacement = %q, before %q, want another one", replaced.ETag, submitted.ETag)
	}
}
