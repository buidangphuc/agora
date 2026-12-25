package store_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestConfirmEmailIsUniqueWithoutCase(t *testing.T) {
	ctx := context.Background()
	pool, repo := mailEnv(t, "u-1")
	seedUser(t, pool, "u-2", "'{buyer}'")
	link := func(user, email, mail string) {
		setPending(t, repo, user, email, mail, mailNow)
		issue(t, repo, mail, "h-"+mail, mailNow)
	}
	link("u-1", "An@example.com", "m-1")
	link("u-2", "an@example.com", "m-2")
	if err := repo.ConfirmEmail(ctx, "h-m-1", mailNow); err != nil {
		t.Fatal(err)
	}
	if err := repo.ConfirmEmail(ctx, "h-m-2", mailNow); !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("second confirmation = %v, want ErrEmailTaken", err)
	}
	wantEmails(t, pool, "u-1", "An@example.com", "")
	wantEmails(t, pool, "u-2", "", "an@example.com")
	if u, err := repo.GetByLogin(ctx, store.LoginID{Email: "an@example.com"}); err != nil || u.ID != "u-1" {
		t.Fatalf("login by address = %+v, %v, want u-1", u, err)
	}

	link("u-1", "Same@example.com", "m-3")
	link("u-2", "same@example.com", "m-4")
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, hash := range []string{"h-m-3", "h-m-4"} {
		wg.Go(func() { errs[i] = repo.ConfirmEmail(ctx, hash, mailNow) })
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), store.ErrEmailTaken) {
		t.Fatalf("parallel confirmations = %v, want one success and one ErrEmailTaken", errs)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM users WHERE lower(email) = 'same@example.com'`); n != 1 {
		t.Fatalf("accounts with the address = %d, want 1", n)
	}
}

func TestListUsersFindsByLogin(t *testing.T) {
	forEachEnv(t, func(t *testing.T, e enfEnv) {
		ctx := context.Background()
		for _, u := range []store.User{
			{ID: "ue-by-1", Phone: "+84912345678", DisplayName: "An", PasswordHash: "x", Roles: []string{"buyer"}},
			{ID: "ue-by-2", Email: "Binh@example.com", EmailVerifiedAt: enfNow, DisplayName: "Bình", PasswordHash: "x", Roles: []string{"buyer"}},
			{ID: "ue-by-3", PasswordHash: "x", Roles: []string{"buyer"}},
		} {
			if _, err := e.users.Create(ctx, u); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []struct {
			query string
			login store.LoginID
			want  string
		}{
			{"0912345678", store.LoginID{Phone: "+84912345678"}, "ue-by-1"},
			{"BINH@example.com", store.LoginID{Email: "binh@example.com"}, "ue-by-2"},
			{"+8491234567", store.LoginID{}, ""},
		} {
			got, _, err := e.users.ListUsers(ctx, store.UserFilter{Query: c.query, Login: c.login}, "", 20)
			var ids []string
			for _, u := range got {
				ids = append(ids, u.ID)
			}
			if err != nil || strings.Join(ids, ",") != c.want {
				t.Errorf("%s: users = %v, %v, want %q", c.query, ids, err, c.want)
			}
		}
		if _, _, err := e.users.ListUsers(ctx, store.UserFilter{}, "not-a-cursor", 20); !errors.Is(err, store.ErrInvalidCursor) {
			t.Errorf("a broken cursor = %v, want ErrInvalidCursor", err)
		}
	})
}
