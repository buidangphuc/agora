package sqlguard_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

func dirWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func source(literal string) string { return "package p\n\nvar q = " + literal + "\n" }

func texts(t *testing.T, dir string, allowed ...sqlguard.Allow) []string {
	t.Helper()
	found, err := sqlguard.Find(dir, allowed...)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, f := range found {
		out = append(out, f.Text)
	}
	return out
}

func TestACodeColumnComparedWithATypedValueIsFound(t *testing.T) {
	cases := map[string]string{
		"`WHERE status = 'active'`":            "status = 'active'",
		"`WHERE l.status<>'released'`":         "status<>'released'",
		"`WHERE state != 'x_y'`":               "state != 'x_y'",
		"`WHERE kind IN ('a', 'b')`":           "kind IN ('a'",
		"`WHERE source NOT IN ('a')`":          "source NOT IN ('a'",
		"`WHERE payment_method = 0`":           "payment_method = 0",
		"`WHERE type >= 2`":                    "type >= 2",
		"`SET held_prior_status = 'held'`":     "held_prior_status = 'held'",
		"`WHERE moderation_reason_code = 'n'`": "moderation_reason_code = 'n'",
		"\"WHERE Scope = 'shop'\"":             "Scope = 'shop'",
		"`if (s.status = 'deleted') {}`":       "status = 'deleted'",
	}
	for literal, want := range cases {
		got := texts(t, dirWith(t, map[string]string{"a.go": source(literal)}))
		if !slices.Equal(got, []string{want}) {
			t.Errorf("%s: found %q, want %q", literal, got, want)
		}
	}
}

func TestParametersColumnsAndEmptyTextAreNotFound(t *testing.T) {
	for _, literal := range []string{
		"`WHERE status = $1`",
		"`WHERE status = ANY($2::text[])`",
		"`SET status = held_prior_status`",
		"`SET moderation_reason_code = ''`",
		"`WHERE ($1 = '' OR status = $1)`",
		"`WHERE status = '`",
		"`WHERE title = 'a'`",
		"`filters.status must be %q`",
		"`?wait_for_status=yellow`",
	} {
		if got := texts(t, dirWith(t, map[string]string{"a.go": source(literal)})); len(got) != 0 {
			t.Errorf("%s: found %q, want nothing", literal, got)
		}
	}
}

func TestSubdirectoriesAreReadAndTestsAndOtherFilesAreNot(t *testing.T) {
	dir := dirWith(t, map[string]string{
		"sub/b.go":   source("`WHERE status = 'a'`"),
		"a_test.go":  source("`WHERE status = 'b'`"),
		"c.sql":      "status = 'c'",
		"comment.go": "package p\n\n// status = 'd'\n",
	})
	found, err := sqlguard.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].File != "sub/b.go" || found[0].Line != 3 {
		t.Errorf("found %+v, want only sub/b.go line 3", found)
	}
}

func TestAnAllowedTextIsLeftOutOnlyInItsFile(t *testing.T) {
	dir := dirWith(t, map[string]string{
		"a.go": source("`WHERE status = 'a'`"),
		"b.go": source("`WHERE status = 'a'`"),
	})
	found, err := sqlguard.Find(dir, sqlguard.Allow{File: "a.go", Text: "status = 'a'", Reason: "r"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].File != "b.go" {
		t.Errorf("found %+v, want only b.go", found)
	}
}

func TestAnAllowEntryThatMatchesNothingOrHasNoReasonFails(t *testing.T) {
	dir := dirWith(t, map[string]string{"a.go": source("`WHERE status = 'a'`")})
	for name, allow := range map[string]sqlguard.Allow{
		"stale":     {File: "a.go", Text: "status = 'gone'", Reason: "r"},
		"no reason": {File: "a.go", Text: "status = 'a'"},
	} {
		if _, err := sqlguard.Find(dir, allow); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestADirectoryWithoutGoFilesFails(t *testing.T) {
	if _, err := sqlguard.Find(t.TempDir()); err == nil {
		t.Error("no error for a directory with nothing to read")
	}
}
