package store_test

import (
	"context"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

func tablesHolding(t *testing.T, pool *pgxpool.Pool, text string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(tables) == 0 {
		t.Fatalf("tables = %v, %v", tables, err)
	}
	var holding []string
	for _, table := range tables {
		var n int
		q := `SELECT count(*) FROM ` + pgx.Identifier{table}.Sanitize() + ` r WHERE strpos(lower(r::text), $1) > 0 OR strpos(lower(r::text), $2) > 0`
		if err := pool.QueryRow(context.Background(), q, text, hex.EncodeToString([]byte(text))).Scan(&n); err != nil {
			t.Fatalf("scan %s: %v", table, err)
		}
		if n > 0 {
			holding = append(holding, table)
		}
	}
	return holding
}

func TestNoTableHoldsTheMailAddressOfAnErasedUser(t *testing.T) {
	pool := notifDB(t)
	sendMock(t, pool, "user-1", "a")
	sendMock(t, pool, "user-2", "b")
	if len(tablesHolding(t, pool, "user-1@example.com")) == 0 {
		t.Fatal("setup: the address is not stored")
	}
	if _, err := store.NewEraser(pool).Erase(context.Background(), "user-1"); err != nil {
		t.Fatal(err)
	}
	if tables := tablesHolding(t, pool, "user-1@example.com"); len(tables) != 0 {
		t.Errorf("the address is still in %v", tables)
	}
	if len(tablesHolding(t, pool, "user-2@example.com")) == 0 {
		t.Error("the address of the other user is gone")
	}
}
