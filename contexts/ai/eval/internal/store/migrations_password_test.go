package store_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

func TestTheReadOnlyPasswordIsOneQuotedLiteralInTheMigration(t *testing.T) {
	const marker = "__EVAL_RO_PASSWORD__"
	source, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ password, literal string }{
		"a plain password":              {"s3cret", `'s3cret'`},
		"a quote inside":                {"o'brien", `'o''brien'`},
		"a quote that closes the text":  {"x'; SELECT 1; --", `'x''; SELECT 1; --'`},
		"only quotes":                   {"''", `''''''`},
		"no password uses the default":  {"", `'eval_ro_local'`},
		"a password that ends in quote": {"end'", `'end'''`},
	} {
		t.Run(name, func(t *testing.T) {
			served := store.MigrationsFor(tc.password)
			entries, err := fs.ReadDir(served, ".")
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(source) {
				t.Fatalf("%d files served, want %d", len(entries), len(source))
			}
			for i, e := range entries {
				if e.Name() != source[i].Name() {
					t.Fatalf("file %d = %s, want %s", i, e.Name(), source[i].Name())
				}
				raw, err := os.ReadFile("migrations/" + e.Name())
				if err != nil {
					t.Fatal(err)
				}
				got, err := fs.ReadFile(served, e.Name())
				if err != nil {
					t.Fatal(err)
				}
				if want := strings.ReplaceAll(string(raw), "'"+marker+"'", tc.literal); string(got) != want {
					t.Errorf("%s differs from its source by more than the password literal %s", e.Name(), tc.literal)
				}
				if strings.Contains(string(got), marker) {
					t.Errorf("%s still holds the marker", e.Name())
				}
			}
			up, err := fs.ReadFile(served, "0001_init.up.sql")
			if err != nil {
				t.Fatal(err)
			}
			if want := "ALTER ROLE eval_ro PASSWORD " + tc.literal + ";\n"; !strings.Contains(string(up), want) {
				t.Errorf("0001_init.up.sql does not hold %q", want)
			}
		})
	}
}
