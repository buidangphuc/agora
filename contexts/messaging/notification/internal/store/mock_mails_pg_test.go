package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
)

func countMails(t *testing.T, pool *pgxpool.Pool, where string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM mock_mails WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func sendMock(t *testing.T, pool *pgxpool.Pool, user, subject string) {
	t.Helper()
	if err := store.NewMockMails(pool).Send(context.Background(), mail.Message{UserID: user, To: user + "@example.com", Subject: subject, Body: "body of " + subject}); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

// Scenario: Account email: The mock sender stores the mail
// Scenario: Account email: Mock mails older than 24 hours are deleted
func TestMockMailsStoreAndPurge(t *testing.T) {
	pool := notifDB(t)
	for _, s := range []string{"new", "young", "old"} {
		sendMock(t, pool, "user-1", s)
	}
	if n := countMails(t, pool, `user_id = 'user-1' AND to_address = 'user-1@example.com' AND subject = 'new' AND body = 'body of new' AND created_at > now() - interval '1 minute'`); n != 1 {
		t.Fatalf("stored mails = %d, want 1", n)
	}
	for subject, age := range map[string]string{"young": "23 hours", "old": "25 hours"} {
		if _, err := pool.Exec(context.Background(), `UPDATE mock_mails SET created_at = now() - $2::interval WHERE subject = $1`, subject, age); err != nil {
			t.Fatal(err)
		}
	}
	n, err := store.NewMockMails(pool).Purge(context.Background(), time.Now().Add(-24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("Purge = %d, %v, want 1", n, err)
	}
	if countMails(t, pool, `subject = 'old'`) != 0 || countMails(t, pool, `true`) != 2 {
		t.Fatal("the purge removed the wrong mail")
	}
}

// Scenario: Account email: The mock mails of an erased user are deleted
func TestEraseDeletesTheMockMailsOfTheUser(t *testing.T) {
	pool := notifDB(t)
	sendMock(t, pool, "user-1", "a")
	sendMock(t, pool, "user-1", "b")
	sendMock(t, pool, "user-2", "c")
	n, err := store.NewEraser(pool).Erase(context.Background(), "user-1")
	if err != nil || n != 2 {
		t.Fatalf("Erase = %d, %v, want 2 rows", n, err)
	}
	if countMails(t, pool, `user_id = 'user-1'`) != 0 || countMails(t, pool, `user_id = 'user-2'`) != 1 {
		t.Fatal("the erasure removed the wrong mails")
	}
}
