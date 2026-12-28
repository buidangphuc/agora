package indextest

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const openSearchImage = "opensearchproject/opensearch:2.19.5@sha256:4ee82ecb35d837a6186c81aaa64c8a5bce71aa956edbd87f1f684ab56af52c44"

var shared = sync.OnceValues(func() (string, error) {
	ctx := context.Background()
	ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        openSearchImage,
			ExposedPorts: []string{"9200/tcp"},
			Env: map[string]string{
				"discovery.type":                                    "single-node",
				"DISABLE_SECURITY_PLUGIN":                           "true",
				"OPENSEARCH_JAVA_OPTS":                              "-Xms512m -Xmx512m",
				"cluster.routing.allocation.disk.threshold_enabled": "false",
			},
			WaitingFor: wait.ForHTTP("/_cluster/health?wait_for_status=yellow&timeout=1s").
				WithPort("9200/tcp").WithStartupTimeout(3 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		_ = testcontainers.TerminateContainer(ctr)
		return "", err
	}
	return ctr.PortEndpoint(ctx, "9200/tcp", "http")
})

func URL(t testing.TB) string {
	t.Helper()
	if url := os.Getenv("OPENSEARCH_TEST_URL"); url != "" {
		return strings.TrimRight(url, "/")
	}
	if err := dockerHealthy(t.Context()); err != nil {
		if os.Getenv("GO_SDK_REQUIRE_DOCKER") == "" {
			t.Skipf("docker unavailable: %v", err)
		}
		t.Fatalf("docker unavailable and GO_SDK_REQUIRE_DOCKER is set: %v", err)
	}
	url, err := shared()
	if err != nil {
		t.Fatalf("start opensearch: %v", err)
	}
	return url
}

func dockerHealthy(ctx context.Context) error {
	p, err := testcontainers.NewDockerProvider()
	if err != nil {
		return err
	}
	defer p.Close()
	return p.Health(ctx)
}
