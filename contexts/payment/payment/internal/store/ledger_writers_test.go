package store_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestOnlyBooksWritesTheLedger(t *testing.T) {
	inserts := regexp.MustCompile(`(?i)INSERT\s+INTO\s+ledger_(batches|entries)\b`)
	changes := regexp.MustCompile(`(?i)\b(UPDATE|DELETE\s+FROM|TRUNCATE(\s+TABLE)?)\s+ledger_(batches|entries)\b`)
	var written []string
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if m := changes.FindString(string(body)); m != "" {
			t.Errorf("%s: %q", path, m)
		}
		for _, m := range inserts.FindAllStringSubmatch(string(body), -1) {
			if filepath.Base(filepath.Dir(path)) != "books" {
				t.Errorf("%s: %q outside the package books", path, m[0])
			}
			written = append(written, m[1])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(written)
	if got := slices.Compact(written); !slices.Equal(got, []string{"batches", "entries"}) {
		t.Errorf("the package books inserts into %v, want both tables", got)
	}
}
