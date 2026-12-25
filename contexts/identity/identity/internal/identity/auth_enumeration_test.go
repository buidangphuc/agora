package identity_test

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type compareSpy struct {
	hashes [][]byte
}

func (c *compareSpy) compare(hash, password []byte) error {
	c.hashes = append(c.hashes, append([]byte(nil), hash...))
	return bcrypt.CompareHashAndPassword(hash, password)
}

func TestLoginUnknownUsernameRunsDummyCompare(t *testing.T) {
	spy := &compareSpy{}
	pending := storetest.NewInMemoryUserRepository()
	if _, err := pending.Create(context.Background(), store.User{ID: "u-pending", Phone: storetest.Phone("pending"), PendingEmail: "pending@example.com", PasswordHash: "x"}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, pending, storetest.NewInMemorySessionRepository()).WithPasswordComparer(spy.compare)
	var unknownErr error
	for i, identifier := range []string{storetest.Phone("no-such-user"), "pending@example.com", "no-such-user"} {
		_, unknownErr = svc.Login(context.Background(), identifier, "password123")
		if !errors.Is(unknownErr, identity.ErrInvalidCredentials) {
			t.Fatalf("%s: err = %v, want ErrInvalidCredentials", identifier, unknownErr)
		}
		if len(spy.hashes) != i+1 {
			t.Fatalf("%s: comparisons = %d, want one more", identifier, len(spy.hashes))
		}
	}
	if cost, err := bcrypt.Cost(spy.hashes[0]); err != nil || cost != bcrypt.DefaultCost {
		t.Fatalf("dummy hash cost = %d err %v, want %d", cost, err, bcrypt.DefaultCost)
	}

	users := storetest.NewInMemoryUserRepository()
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if _, err := users.Create(context.Background(), store.User{ID: "u-known", Phone: storetest.Phone("known"), PasswordHash: string(hash), Roles: []string{"buyer"}}); err != nil {
		t.Fatal(err)
	}
	spy2 := &compareSpy{}
	svc2 := newSvc(t, users, storetest.NewInMemorySessionRepository()).WithPasswordComparer(spy2.compare)
	_, wrongErr := svc2.Login(context.Background(), storetest.Phone("known"), "wrong-password")
	if wrongErr == nil || wrongErr.Error() != unknownErr.Error() {
		t.Fatalf("wrong password error %v differs from unknown identifier error %v", wrongErr, unknownErr)
	}
	if len(spy2.hashes) != 1 {
		t.Fatalf("known-user comparisons = %d, want 1", len(spy2.hashes))
	}
}
