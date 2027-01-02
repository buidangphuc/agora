package store_test

import (
	"strings"
	"testing"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheChecksOfAMessageMatchTheGoRules(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).App)
	if _, err := pool.Exec(t.Context(), `INSERT INTO chat_threads (id, buyer_id, seller_id) VALUES ('t', 'b', 's')`); err != nil {
		t.Fatal(err)
	}
	n := 0
	insert := func(kind int32, content, payload string) error {
		n++
		_, err := pool.Exec(t.Context(), `INSERT INTO chat_messages (id, thread_id, sender_id, content, message_type, payload) VALUES ($1, 't', 'b', $2, $3, $4)`,
			string(rune('a'+n)), content, kind, payload)
		return err
	}
	for kind, name := range chatv1.MessageType_name {
		if err := insert(kind, strings.Repeat("ạ", 4000), ""); err != nil {
			t.Errorf("%s is refused: %v", name, err)
		}
	}
	for name, err := range map[string]error{
		"an unknown type":    insert(int32(len(chatv1.MessageType_name)), "x", ""),
		"a too long content": insert(0, strings.Repeat("a", 4001), ""),
		"a payload":          insert(0, "x", `{"k":1}`),
	} {
		if err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
