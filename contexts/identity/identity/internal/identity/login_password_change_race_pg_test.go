package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestLoginThatCheckedTheOldPasswordGetsNoSessionAfterThePasswordChanged_Postgres(t *testing.T) {
	const username, oldPassword, newPassword = "race-user", "old-password", "new-password"
	replace := map[string]func(ctx context.Context, pool *pgxpool.Pool, svc *identity.AuthService, userID string) error{
		"change": func(ctx context.Context, _ *pgxpool.Pool, svc *identity.AuthService, userID string) error {
			return svc.ChangePassword(ctx, userID, "", oldPassword, newPassword)
		},
		"reset": func(ctx context.Context, pool *pgxpool.Pool, svc *identity.AuthService, userID string) error {
			token, err := insertResetToken(ctx, pool, userID, time.Now())
			if err != nil {
				return err
			}
			return svc.ResetPassword(ctx, token, newPassword)
		},
	}
	for name, replacePassword := range replace {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dsn := testkit.Schema(t, testkit.SharedPostgres(t))
			if err := migrate.Up(ctx, dsn, store.Migrations()); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			pool, err := pgxpool.New(ctx, dsn)
			if err != nil {
				t.Fatalf("open pool: %v", err)
			}
			t.Cleanup(pool.Close)
			svc := newSvc(t, store.NewPostgresUserRepository(pool), store.NewPostgresSessionRepository(pool))
			registered, err := svc.Register(ctx, storetest.Phone(username), oldPassword, "buyer")
			if err != nil {
				t.Fatalf("register: %v", err)
			}

			replaced := false
			svc.WithPasswordComparer(func(hash, password []byte) error {
				err := bcrypt.CompareHashAndPassword(hash, password)
				if err == nil && !replaced {
					replaced = true
					if rerr := replacePassword(ctx, pool, svc, registered.UserID); rerr != nil {
						t.Errorf("replace password: %v", rerr)
					}
				}
				return err
			})
			res, loginErr := svc.Login(ctx, storetest.Phone(username), oldPassword)
			if !replaced {
				t.Fatal("the password was not replaced during the login")
			}
			if !errors.Is(loginErr, identity.ErrInvalidCredentials) {
				t.Errorf("login error = %v, want ErrInvalidCredentials", loginErr)
			}
			var live int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`, registered.UserID).Scan(&live); err != nil {
				t.Fatalf("count live sessions: %v", err)
			}
			if live != 0 {
				t.Errorf("live sessions from the old password = %d, want 0", live)
			}
			if res.RefreshToken != "" {
				if _, err := svc.RefreshSession(ctx, res.RefreshToken); err == nil {
					t.Error("the refresh token obtained with the old password still works")
				}
			}
			if _, err := svc.Login(ctx, storetest.Phone(username), newPassword); err != nil {
				t.Errorf("login with the new password: %v", err)
			}
		})
	}
}
