package app

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const sdkModule = "github.com/buidangphuc/agora/platform-core/packages/go-sdk"

var sdkTagRe = regexp.MustCompile(`^v1\.\d+\.\d+$`)

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(serviceRoot(t), rel))
	if err != nil {
		t.Fatalf("%s must exist: %v", rel, err)
	}
	return string(b)
}

func TestScaffoldModuleRequiresSDKV1Tag_EO16(t *testing.T) {
	gomod := read(t, "go.mod")
	if !strings.Contains(gomod, "module github.com/buidangphuc/team-eval\n") {
		t.Error("module path must be github.com/buidangphuc/team-eval")
	}
	if strings.Contains(gomod, "replace") {
		t.Error("go.mod must contain no replace directive")
	}
	found := false
	for _, line := range strings.Split(gomod, "\n") {
		f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require "))
		if len(f) >= 2 && f[0] == sdkModule {
			found = true
			if !sdkTagRe.MatchString(f[1]) {
				t.Errorf("go-sdk must be a v1 tagged release, got %q", f[1])
			}
		}
	}
	if !found {
		t.Error("go.mod must require go-sdk")
	}
}

func TestScaffoldLayout_EO16(t *testing.T) {
	root := serviceRoot(t)
	for _, rel := range []string{
		"cmd/server/main.go",
		"internal/app",
		"internal/config",
		"internal/store",
		"internal/rpc",
		"Dockerfile",
		"Makefile",
		"buf.gen.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("%s must exist: %v", rel, err)
		}
	}
}

func TestScaffoldMakefileUsesSharedFiles_EO16(t *testing.T) {
	mk := read(t, "Makefile")
	for _, want := range []string{
		"SERVICE := team-eval",
		"GRPC_PORT := 50067",
		"LINT_CONFIG := ../platform-core/packages/go-sdk/.golangci.yml",
		"include ../platform-core/make/go-service.mk",
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("Makefile must contain %q", want)
		}
	}
}

func TestScaffoldDockerfileRunsNonRoot_EO16(t *testing.T) {
	df := read(t, "Dockerfile")
	if !strings.Contains(df, "USER nonroot:nonroot") {
		t.Error("Dockerfile must run as nonroot")
	}
	if !strings.Contains(df, "EXPOSE 50067") || !strings.Contains(df, "GRPC_PORT=50067") {
		t.Error("Dockerfile must expose and default to port 50067")
	}
	if !strings.Contains(df, "./cmd/server") {
		t.Error("Dockerfile must build ./cmd/server")
	}
}

func TestScaffoldBufGenTargetsEvalStubs_EO16(t *testing.T) {
	bg := read(t, "buf.gen.yaml")
	if !strings.Contains(bg, "github.com/buidangphuc/team-eval/generated") {
		t.Error("buf.gen.yaml must set go_package_prefix to team-eval/generated")
	}
	if !strings.Contains(bg, "out: generated") {
		t.Error("buf.gen.yaml must generate into generated")
	}
	if !strings.Contains(bg, "- directory: ../platform-core/packages/proto\n") {
		t.Error("buf.gen.yaml must read the platform-core contract")
	}
}
