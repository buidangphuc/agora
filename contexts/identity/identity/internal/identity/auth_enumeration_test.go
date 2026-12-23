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
	svc := newSvc(t, storetest.NewInMemoryUserRepository(), storetest.NewInMemorySessionRepository()).WithPasswordComparer(spy.compare)
	_, unknownErr := svc.Login(context.Background(), "no-such-user", "password123")
	if !errors.Is(unknownErr, identity.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", unknownErr)
	}
	if len(spy.hashes) != 1 {
		t.Fatalf("comparisons = %d, want 1", len(spy.hashes))
	}
	if cost, err := bcrypt.Cost(spy.hashes[0]); err != nil || cost != bcrypt.DefaultCost {
		t.Fatalf("dummy hash cost = %d err %v, want %d", cost, err, bcrypt.DefaultCost)
	}

	users := storetest.NewInMemoryUserRepository()
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if _, err := users.Create(context.Background(), store.User{ID: "u-known", Username: "known", PasswordHash: string(hash), Roles: []string{"buyer"}}); err != nil {
		t.Fatal(err)
	}
	spy2 := &compareSpy{}
	svc2 := newSvc(t, users, storetest.NewInMemorySessionRepository()).WithPasswordComparer(spy2.compare)
	_, wrongErr := svc2.Login(context.Background(), "known", "wrong-password")
	if wrongErr == nil || wrongErr.Error() != unknownErr.Error() {
		t.Fatalf("wrong password error %v differs from unknown username error %v", wrongErr, unknownErr)
	}
	if len(spy2.hashes) != 1 {
		t.Fatalf("known-user comparisons = %d, want 1", len(spy2.hashes))
	}
}
