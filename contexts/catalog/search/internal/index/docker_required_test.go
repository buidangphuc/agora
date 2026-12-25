package index_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestIndexTestsWithoutDockerFailOnlyWhenItIsRequired(t *testing.T) {
	const probe = "TestIT_CreatedAt_UpdatedDoesNotChangeIt"
	for _, tc := range []struct{ name, required, want string }{
		{"required", "1", "--- FAIL: " + probe},
		{"optional", "", "--- SKIP: " + probe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+probe+"$", "-test.v", "-test.count=1")
			cmd.Env = append(os.Environ(),
				"OPENSEARCH_TEST_URL=",
				"DOCKER_CERT_PATH="+t.TempDir(),
				"GO_SDK_REQUIRE_DOCKER="+tc.required,
			)
			out, _ := cmd.CombinedOutput()
			if !strings.Contains(string(out), tc.want) || !strings.Contains(string(out), "docker unavailable") {
				t.Fatalf("want %q because docker is unavailable, got:\n%s", tc.want, out)
			}
		})
	}
}
