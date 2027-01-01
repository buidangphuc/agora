package store_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const (
	neutralTitle = "Tin nhắn mới"
	neutralBody  = "Nội dung đã bị xoá"
)

func chatNotice(t *testing.T, pool *pgxpool.Pool, id, recipient, sender string) {
	t.Helper()
	n := &notificationv1.Notification{
		Id: id, UserId: recipient, Title: "Tin nhắn mới từ " + sender, Body: "text of " + sender,
		Type: notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT, LinkUrl: "/chat/" + id,
		Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER,
		Code:     notificationv1.NotificationCode_NOTIFICATION_CODE_CHAT_MESSAGE_RECIPIENT,
		Params: &notificationv1.NotificationParams{
			SenderName: proto.String(sender), MessageExcerpt: proto.String("text of " + sender),
		},
	}
	if _, err := store.NewNotifications(pool).CreateNotificationFrom(context.Background(), n, sender); err != nil {
		t.Fatalf("seed chat notice: %v", err)
	}
}

func noticeRows(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	return eraseDump(t, pool, `SELECT concat_ws('|', id, user_id, title, body, code, params::text, link_url, coalesce(actor_id, '-')) FROM notifications ORDER BY id`)
}

func erasedHashes(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	return eraseDump(t, pool, `SELECT user_hash FROM notification_erased_users ORDER BY user_hash`)
}

func hashOf(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

func TestErasingASenderNeutralisesTheNoticesOfOthers(t *testing.T) {
	pool := notifDB(t)
	chatNotice(t, pool, "n1", "b", "a")
	chatNotice(t, pool, "n2", "c", "a")
	chatNotice(t, pool, "n3", "b", "d")
	if _, err := store.NewNotifications(pool).CreateNotification(context.Background(), note("n4", "b", "order")); err != nil {
		t.Fatalf("seed order notice: %v", err)
	}

	eraseOK(t, store.NewEraser(pool), "a")

	want := []string{
		`n1|b|||20|{"senderErased": true}|/chat/n1|-`,
		`n2|c|||20|{"senderErased": true}|/chat/n2|-`,
		`n3|b|Tin nhắn mới từ d|text of d|20|{"senderName": "d", "messageExcerpt": "text of d"}|/chat/n3|d`,
		"n4|b|order|b-order|0|{}|/x|-",
	}
	if got := noticeRows(t, pool); !reflect.DeepEqual(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
	if got := erasedHashes(t, pool); !reflect.DeepEqual(got, []string{hashOf("a")}) {
		t.Fatalf("hashes = %q", got)
	}
}

func TestAFailedErasureLeavesNoHash(t *testing.T) {
	pool, owner := notifDBWithOwner(t)
	chatNotice(t, pool, "n1", "b", "a")
	if _, err := store.NewPrefs(pool).Upsert(context.Background(), "a", &notificationv1.NotificationPrefs{}); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(context.Background(), `
		CREATE FUNCTION fail_erase() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$;
		CREATE TRIGGER fail_erase_prefs BEFORE DELETE ON notification_prefs FOR EACH ROW EXECUTE FUNCTION fail_erase()`); err != nil {
		t.Fatal(err)
	}
	before := noticeRows(t, pool)

	if _, err := store.NewEraser(pool).Erase(context.Background(), "a"); err == nil {
		t.Fatal("Erase must return the store failure")
	}
	if got := erasedHashes(t, pool); len(got) != 0 {
		t.Errorf("hashes after a failed erasure = %q", got)
	}
	if got := noticeRows(t, pool); !reflect.DeepEqual(got, before) {
		t.Errorf("notices changed: %q, want %q", got, before)
	}
}

func TestAnErasedSenderHashIsDeletedAfter14Days(t *testing.T) {
	pool := notifDB(t)
	now := time.Now()
	for hash, days := range map[string]int{"old": 15, "young": 13} {
		if _, err := pool.Exec(context.Background(), `INSERT INTO notification_erased_users (user_hash, erased_at) VALUES ($1, $2)`, hash, now.AddDate(0, 0, -days)); err != nil {
			t.Fatal(err)
		}
	}

	n, err := store.PurgeErasedSenders(context.Background(), pool, now.Add(-store.ErasedSenderRetention))
	if err != nil || n != 1 {
		t.Fatalf("purge = %d, %v, want 1", n, err)
	}
	if got := erasedHashes(t, pool); !reflect.DeepEqual(got, []string{"young"}) {
		t.Fatalf("hashes = %q, want young only", got)
	}
}

func TestMigration0002NeutralisesOlderChatNotices(t *testing.T) {
	ctx := context.Background()
	dir := os.DirFS(testkit.UnitMigrations(t))
	first := fstest.MapFS{}
	for _, name := range []string{"0001_init.up.sql", "0001_init.down.sql"} {
		data, err := fs.ReadFile(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		first[name] = &fstest.MapFile{Data: data}
	}
	db := testkit.EmptyDB(t)
	if err := migrate.Up(ctx, db.Owner, first); err != nil {
		t.Fatalf("migrate to 0001: %v", err)
	}
	pool := openPool(t, db.App)
	for id, kind := range map[string]notificationv1.NotificationType{
		"chat":  notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT,
		"order": notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER,
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO notifications (id, user_id, title, body, type) VALUES ($1, 'b', 'name', 'text', $2)`, id, int(kind)); err != nil {
			t.Fatal(err)
		}
	}

	second := fstest.MapFS{}
	for name, file := range first {
		second[name] = file
	}
	for _, name := range []string{"0002_erased_senders.up.sql", "0002_erased_senders.down.sql"} {
		data, err := fs.ReadFile(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		second[name] = &fstest.MapFile{Data: data}
	}
	if err := migrate.Up(ctx, db.Owner, second); err != nil {
		t.Fatalf("migrate to 0002: %v", err)
	}

	want := []string{"chat|" + neutralTitle + "|" + neutralBody, "order|name|text"}
	if got := eraseDump(t, pool, `SELECT concat_ws('|', id, title, body) FROM notifications ORDER BY id`); !reflect.DeepEqual(got, want) {
		t.Fatalf("notices = %q, want %q", got, want)
	}
}
