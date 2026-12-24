package migrate_test

import (
	"context"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
)

func TestUpNeverShowsThePasswordOfAMalformedURL(t *testing.T) {
	const password = "not-for-the-job-log"
	for name, target := range map[string]string{
		"port is not a number":           "postgres://svc:" + password + "@127.0.0.1:port/db",
		"unescaped percent in password":  "postgres://svc:" + password + "%zz@127.0.0.1:1/db",
		"unescaped slash in password":    "postgres://svc:" + password + "/x@127.0.0.1:1/db",
		"unescaped fragment in password": "postgresql://svc:" + password + "#x@127.0.0.1:1/db",
		"slash after leading digits":     "postgres://svc:123/" + password + "@127.0.0.1:1/db",
		"slash after an at sign":         "postgres://svc:x@123/" + password + "@127.0.0.1:1/db",
	} {
		t.Run(name, func(t *testing.T) {
			err := migrate.Up(context.Background(), target, fsys(goodUp))
			if err == nil {
				t.Fatal("Up returned nil")
			}
			if strings.Contains(err.Error(), password) {
				t.Error("error contains the database password")
			}
			if !strings.Contains(err.Error(), "database URL") {
				t.Error("error does not say that the database URL is wrong")
			}
		})
	}
}

func TestUpAcceptsAnEncodedAtSignInTheDatabaseName(t *testing.T) {
	err := migrate.Up(context.Background(), "postgres://svc:pw@127.0.0.1:1/a%40b", fsys(goodUp))
	if err == nil {
		t.Fatal("Up returned nil without a database")
	}
	if strings.Contains(err.Error(), "malformed") {
		t.Errorf("a valid database URL is refused: %v", err)
	}
}
