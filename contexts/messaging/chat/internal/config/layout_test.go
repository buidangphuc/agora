package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestSharedMakeAndLintAreReferenced(t *testing.T) {
	root := serviceRoot(t)
	for _, name := range []string{"Makefile", ".golangci.yml", "go-service.mk"} {
		err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() && (info.Name() == "generated" || info.Name() == ".git") {
				return filepath.SkipDir
			}
			if !info.IsDir() && info.Name() == name {
				t.Errorf("%s must not exist under team-chat", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestMainOnlyCallsAppRun(t *testing.T) {
	// scenario: main stays a thin entry point
	b, err := os.ReadFile(filepath.Join(serviceRoot(t), "cmd", "server", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, want := range []string{"config.Load", "app.Run", "app.Migrate", "signal.NotifyContext"} {
		if !strings.Contains(src, want) {
			t.Errorf("main.go lacks %s", want)
		}
	}
	for _, bad := range []string{
		"internal/bootstrap", "internal/observability", "internal/grpcserver", "internal/handler",
		"internal/repository", "internal/service", "internal/events", "internal/store", "internal/rpc",
		"pgxpool", "kafkax", "packages/go/pkg/outbox", "google.golang.org/grpc\"",
	} {
		if strings.Contains(src, bad) {
			t.Errorf("main.go references %s", bad)
		}
	}
	if n := strings.Count(src, "\n"); n > 45 {
		t.Errorf("main.go has %d lines, want the short ADR-0016 shape", n)
	}
	for _, gone := range []string{"bootstrap", "observability", "grpcserver"} {
		if _, err := os.Stat(filepath.Join(serviceRoot(t), "internal", gone)); !os.IsNotExist(err) {
			t.Errorf("internal/%s must be deleted", gone)
		}
	}
}
