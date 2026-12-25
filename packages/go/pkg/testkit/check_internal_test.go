package testkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckMigrationsNamesTheBrokenRule(t *testing.T) {
	const good = "CREATE TABLE parts (id BIGSERIAL PRIMARY KEY);"
	for _, c := range []struct{ name, up, want string }{
		{"a correct folder passes", good, ""},
		{"broken SQL", "CREATE TABEL parts;", "first run"},
		{"a table the service cannot write", good + "REVOKE INSERT ON parts FROM part_app;", "part_app lacks rights on parts"},
		{"a sequence the service cannot use", good + "REVOKE ALL ON SEQUENCE parts_id_seq FROM part_app;", "part_app lacks rights on parts_id_seq"},
		{"a writable version table", good + "GRANT UPDATE ON schema_migrations TO part_app;", `part_app may run "UPDATE schema_migrations SET dirty = true"`},
		{"a readable version table", good + "GRANT SELECT ON schema_migrations TO part_app;", `part_app may run "SELECT * FROM schema_migrations"`},
		{"a version table that can be emptied", good + "GRANT TRUNCATE ON schema_migrations TO part_app;", `part_app may run "TRUNCATE schema_migrations"`},
		{"a writable column of the version table", good + "GRANT UPDATE (version) ON schema_migrations TO part_app;", "part_app has too many rights on table schema_migrations"},
		{"a table that can be emptied", good + "CREATE TABLE tyres (id int); GRANT TRUNCATE ON tyres TO part_app;", "part_app has too many rights on table tyres"},
		{"a writable schema", good + "GRANT CREATE ON SCHEMA public TO part_app;", `part_app may run "CREATE TABLE testkit_probe (id int)"`},
		{"a writable database", good + "DO $$ BEGIN EXECUTE format('GRANT CREATE ON DATABASE %I TO part_app', current_database()); END $$;", `part_app may run "CREATE SCHEMA testkit_probe"`},
		{"another schema the service can change", good + "CREATE SCHEMA extra; GRANT ALL ON SCHEMA extra TO part_app;", "part_app has too many rights on schema extra"},
		{"a table in another schema the service cannot use", good + "CREATE SCHEMA extra; CREATE TABLE extra.bolts (id int);", "part_app lacks rights on extra.bolts"},
		{"a schema the service has no part in", good + "CREATE SCHEMA extra; CREATE VIEW extra.totals AS SELECT count(*) FROM parts;", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "part")
			if err := os.Mkdir(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "0001_init.up.sql"), []byte(c.up), 0o600); err != nil {
				t.Fatal(err)
			}
			err := checkMigrations(t, dir)
			if c.want == "" && err != nil {
				t.Fatalf("err = %v, want none", err)
			}
			if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if err != nil && strings.Contains(err.Error(), "%!") {
				t.Fatalf("malformed message: %v", err)
			}
		})
	}
}
