package testkit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	tcexec "github.com/testcontainers/testcontainers-go/exec"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
)

const bootstrapScript = "infra/compose/postgres-init/10-create-service-databases.sh"

var servicesLine = regexp.MustCompile(`(?m)^SERVICES=".*"$`)

type DB struct {
	App   string
	Owner string
}

func (db DB) As(role, password string) string {
	return withLogin(db.App, role, password)
}

func MigratedDB(t testing.TB) DB {
	t.Helper()
	return MigratedFrom(t, UnitMigrations(t))
}

func EmptyDB(t testing.TB) DB {
	t.Helper()
	return emptyDB(t, filepath.Base(UnitMigrations(t)))
}

func MigratedFrom(t testing.TB, dir string) DB {
	t.Helper()
	unit := filepath.Base(dir)
	base := bootstrapped(t, unit)
	template := templates.get(t, "migrate "+dir, func() (string, error) {
		name := randomName(unit)
		if err := adminExec("CREATE DATABASE " + name + " TEMPLATE " + base + " OWNER " + unit + "_owner"); err != nil {
			return "", err
		}
		return name, migrate.Up(context.Background(), roleURLs(unit, name).Owner, os.DirFS(dir))
	})
	return cloneDB(t, unit, template)
}

func UnitMigrations(t testing.TB) string {
	t.Helper()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 3 || parts[0] != "contexts" {
		t.Fatalf("%s is not inside a unit of contexts/", rel)
	}
	return filepath.Join(root, "contexts", parts[1], "migrations", parts[2])
}

func emptyDB(t testing.TB, unit string) DB {
	t.Helper()
	return cloneDB(t, unit, bootstrapped(t, unit))
}

type onceEach struct {
	mu    sync.Mutex
	names map[string]string
	errs  map[string]error
}

var templates = onceEach{names: map[string]string{}, errs: map[string]error{}}

func (o *onceEach) get(t testing.TB, key string, build func() (string, error)) string {
	t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, built := o.names[key]; !built {
		o.names[key], o.errs[key] = build()
	}
	if err := o.errs[key]; err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return o.names[key]
}

func bootstrapped(t testing.TB, unit string) string {
	t.Helper()
	SharedPostgres(t)
	return templates.get(t, "bootstrap "+unit, func() (string, error) {
		return unit + "_db", bootstrap(context.Background(), unit)
	})
}

func bootstrap(ctx context.Context, unit string) error {
	root, err := repositoryRoot()
	if err != nil {
		return err
	}
	script, err := os.ReadFile(filepath.Join(root, bootstrapScript)) //nolint:gosec
	if err != nil {
		return err
	}
	if !servicesLine.Match(script) {
		return fmt.Errorf("%s has no SERVICES line", bootstrapScript)
	}
	script = servicesLine.ReplaceAll(script, []byte(`SERVICES="`+unit+`"`))
	path := "/tmp/bootstrap-" + unit + ".sh"
	if err := shared.ctr.CopyToContainer(ctx, script, path, 0o755); err != nil {
		return err
	}
	code, out, err := shared.ctr.Exec(ctx, []string{"sh", path}, tcexec.Multiplexed())
	if err != nil {
		return err
	}
	if code != 0 {
		text, _ := io.ReadAll(out)
		return fmt.Errorf("exit %d: %s", code, text)
	}
	return nil
}

func cloneDB(t testing.TB, unit, template string) DB {
	t.Helper()
	name := randomName(unit)
	if err := adminExec("CREATE DATABASE " + name + " TEMPLATE " + template + " OWNER " + unit + "_owner"); err != nil {
		t.Fatalf("clone %s: %v", template, err)
	}
	t.Cleanup(func() {
		if err := adminExec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	})
	return roleURLs(unit, name)
}

func adminExec(sql string) error {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, shared.url)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

func roleURLs(unit, database string) DB {
	u, err := url.Parse(shared.url)
	if err != nil {
		return DB{}
	}
	u.Path = "/" + database
	return DB{
		App:   withLogin(u.String(), unit+"_app", unit+"_app_pass"),
		Owner: withLogin(u.String(), unit+"_migrator", unit+"_migrator_pass"),
	}
}

func withLogin(raw, role, password string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = url.UserPassword(role, password)
	return u.String()
}

func randomName(unit string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return unit + "_" + hex.EncodeToString(b[:])
}

func repositoryRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		if filepath.Dir(dir) == dir {
			return "", errors.New("no go.mod above the working directory")
		}
		dir = filepath.Dir(dir)
	}
}
