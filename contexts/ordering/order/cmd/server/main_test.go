package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const closedDatabaseURL = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"

func buildServer(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

type result struct {
	code           int
	stdout, stderr string
}

func runServer(t *testing.T, bin string, env []string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}, env...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("server %v did not exit within 15s", args)
	}
	code := 0
	if err != nil {
		ee := &exec.ExitError{}
		ok := errors.As(err, &ee)
		if !ok {
			t.Fatalf("run: %v", err)
		}
		code = ee.ExitCode()
	}
	return result{code, so.String(), se.String()}
}

func TestUnknownSubcommandRefused(t *testing.T) {
	// scenario: An unknown subcommand is refused
	bin := buildServer(t)
	for _, args := range [][]string{{"migrate", "up"}, {"migrate", "down"}, {"serve"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := runServer(t, bin, []string{"ENV=local", "DATABASE_URL=" + closedDatabaseURL}, args...)
			if r.code != 2 {
				t.Fatalf("exit = %d, want 2; stderr: %s", r.code, r.stderr)
			}
			out := r.stderr + r.stdout
			if !strings.Contains(strings.ToLower(out), "usage") || strings.Contains(out, "migrate") {
				t.Errorf("want a usage message that names no migrate command: %q", out)
			}
			if strings.Contains(out, "127.0.0.1:1") {
				t.Errorf("the refusal touched the database: %q", out)
			}
		})
	}
}
