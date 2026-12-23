package gosdk

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	rootModule     = "github.com/buidangphuc/agora"
	sdkImport      = rootModule + "/packages/go/pkg/"
	releasedModule = rootModule + "/platform-core/packages/go-sdk"
	oldImport      = "github.com/buidangphuc/platform-core/"
)

func platformCore(t *testing.T, elem ...string) string {
	t.Helper()
	return filepath.Join(append([]string{"..", "..", "platform-core"}, elem...)...)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestPackagesBelongToTheRootModule(t *testing.T) {
	for _, f := range []string{"go.mod", "go.sum"} {
		if exists(f) {
			t.Errorf("packages/go/%s exists, want only the root module", f)
		}
	}
	mod := readFile(t, filepath.Join("..", "..", "go.mod"))
	first := strings.TrimSpace(strings.SplitN(mod, "\n", 2)[0])
	if first != "module "+rootModule {
		t.Errorf("go.mod module line = %q, want %q", first, "module "+rootModule)
	}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || p == "release_test.go" {
			return nil
		}
		for _, old := range []string{oldImport, releasedModule} {
			if strings.Contains(readFile(t, p), old) {
				t.Errorf("%s still references %s", p, old)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLastReleaseIsDocumented(t *testing.T) {
	heading := regexp.MustCompile(`(?m)^## \[?v\d+\.\d+\.\d+\]?`)
	cl := readFile(t, "CHANGELOG.md")
	h := heading.FindString(cl)
	if !regexp.MustCompile(`^## \[?v1\.2\.0\]?$`).MatchString(h) {
		t.Errorf("first release heading of CHANGELOG.md = %q, want \"## v1.2.0\"", h)
	}
	if !regexp.MustCompile(`(?m)^Last release: v1\.2\.0\b`).MatchString(readFile(t, "README.md")) {
		t.Errorf("README.md has no line \"Last release: v1.2.0\"")
	}
}

func TestVendoringToolingIsRemoved(t *testing.T) {
	for _, f := range []string{"sync-go-sdk.sh", "sync-go-sdk_test.sh", "check-go-sdk-vendor.sh", "check-go-sdk-vendor_test.sh"} {
		if exists(platformCore(t, "tools", f)) {
			t.Errorf("platform-core/tools/%s still exists", f)
		}
	}
	root := filepath.Join("..", "..")
	for _, f := range []string{filepath.Join(".github", "workflows", "asdlc-gates.yml"), filepath.Join("scripts", "asdlc", "ci_local.sh")} {
		p := filepath.Join(root, f)
		if !exists(p) {
			continue
		}
		body := readFile(t, p)
		for _, n := range []string{"sync-go-sdk", "check-go-sdk-vendor"} {
			if strings.Contains(body, n) {
				t.Errorf("%s still references %s", f, n)
			}
		}
	}
}

func TestSharedLintConfigIsServiceNeutral(t *testing.T) {
	cfg := readFile(t, ".golangci.yml")
	if strings.Contains(cfg, "BEGIN service-local") || strings.Contains(cfg, "END service-local") {
		t.Errorf(".golangci.yml still has a service-local block")
	}
	var prefixes []string
	lines := strings.Split(cfg, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "local-prefixes:" {
			continue
		}
		for _, n := range lines[i+1:] {
			s := strings.TrimSpace(n)
			if !strings.HasPrefix(s, "- ") {
				break
			}
			prefixes = append(prefixes, strings.Trim(strings.TrimPrefix(s, "- "), `"'`))
		}
	}
	if len(prefixes) != 1 || prefixes[0] != "github.com/buidangphuc" {
		t.Errorf("local-prefixes = %v, want [github.com/buidangphuc]", prefixes)
	}
}

func lintRules(t *testing.T) []string {
	t.Helper()
	var rules []string
	inRules := false
	var cur []string
	flush := func() {
		if cur != nil {
			rules = append(rules, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for _, line := range strings.Split(readFile(t, ".golangci.yml"), "\n") {
		s := strings.TrimSpace(line)
		if s == "rules:" {
			inRules = true
			continue
		}
		if !inRules {
			continue
		}
		if s != "" && !strings.HasPrefix(line, " ") {
			break
		}
		if strings.HasPrefix(s, "#") {
			continue
		}
		if strings.HasPrefix(s, "- ") && strings.HasPrefix(strings.TrimLeft(line, " "), "- ") && len(line)-len(strings.TrimLeft(line, " ")) <= 6 {
			flush()
			cur = []string{s}
			continue
		}
		if cur != nil && s != "" {
			cur = append(cur, s)
		}
	}
	flush()
	return rules
}

func TestServiceExclusionsArePathScoped(t *testing.T) {
	rules := lintRules(t)
	if len(rules) == 0 {
		t.Fatalf("no exclusion rules parsed from .golangci.yml")
	}
	pathRe := regexp.MustCompile(`(?m)^(?:- )?path:\s*["']?([^"'\n]+)`)
	for _, r := range rules {
		m := pathRe.FindStringSubmatch(r)
		names := strings.Contains(r, "contexts/") || strings.Contains(r, "edge/")
		switch {
		case m == nil && names:
			t.Errorf("rule without path names a service:\n%s", r)
		case m != nil && names && !strings.HasPrefix(strings.TrimSpace(m[1]), "contexts/") && !strings.HasPrefix(strings.TrimSpace(m[1]), "edge/"):
			t.Errorf("rule names a service but path %q does not start with its directory:\n%s", m[1], r)
		}
	}
}

func readmeRow(t *testing.T, name string) string {
	t.Helper()
	for _, l := range strings.Split(readFile(t, "README.md"), "\n") {
		if strings.HasPrefix(l, "| `"+name+"` |") {
			return l
		}
	}
	t.Fatalf("README.md has no table row for %s", name)
	return ""
}

func TestReadmeDropsOpenOrLocalAndDocumentsReflection(t *testing.T) {
	rd := readFile(t, "README.md")
	if strings.Contains(readmeRow(t, "postgres"), "OpenOrLocal") {
		t.Errorf("README postgres row still mentions OpenOrLocal")
	}
	for i, l := range strings.Split(rd, "\n") {
		if strings.Contains(l, "OpenOrLocal") && !strings.Contains(strings.ToLower(l), "removed") {
			t.Errorf("README.md line %d still documents OpenOrLocal: %q", i+1, l)
		}
		if strings.Contains(l, "GRPC_REFLECTION_ENABLED") && regexp.MustCompile(`(?i)does not exist|no such`).MatchString(l) {
			t.Errorf("README.md line %d says GRPC_REFLECTION_ENABLED does not exist: %q", i+1, l)
		}
	}
	requireAll(t, "README grpcx row", readmeRow(t, "grpcx"), "GRPC_REFLECTION_ENABLED", "staging", "prod")
	requireAll(t, "README healthx row", readmeRow(t, "healthx"), "liveness")
	requireAll(t, "README.md", rd, sdkImport, "probes.livenessService: liveness")
}

func TestChangelogV102DescribesChanges(t *testing.T) {
	sec := releaseSection(t, "v1.0.2")
	requireAll(t, "CHANGELOG v1.0.2 section", sec, "OpenOrLocal", "GRPC_REFLECTION_ENABLED", "liveness", "reflection")
	if !regexp.MustCompile(`(?mi)^.*removed.*OpenOrLocal|^.*OpenOrLocal.*removed`).MatchString(sec) {
		t.Errorf("CHANGELOG v1.0.2 does not list OpenOrLocal as removed")
	}
}

func TestChangelogV110DescribesChanges(t *testing.T) {
	sec := releaseSection(t, "v1.1.0")
	requireAll(t, "CHANGELOG v1.1.0 section", sec, "RetryBudget", "dlq-redrive", "outbox.rows", "ENV", "wrapped")
}

func TestChangelogV111DescribesChanges(t *testing.T) {
	sec := releaseSection(t, "v1.1.1")
	requireAll(t, "CHANGELOG v1.1.1 section", sec, "ErrRecordTimeout", "StopAfter", "NewClient", "messaging.kafka.message.key", "Upgrade notes")
}

func TestChangelogV120DescribesChanges(t *testing.T) {
	sec := releaseSection(t, "v1.2.0")
	requireAll(t, "CHANGELOG v1.2.0 section", sec, "Reason", "Domain", "ErrorInfo", "NewErrorTable", "Upgrade notes")
	requireAll(t, "README grpcx row", readmeRow(t, "grpcx"), "Reason", "Domain", "ErrorInfo")
}
