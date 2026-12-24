package mail_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
)

type recordingSender struct{ sent []mail.Message }

func (s *recordingSender) Send(_ context.Context, m mail.Message) error {
	s.sent = append(s.sent, m)
	return nil
}

func adapters(t *testing.T, active string) *mockdata.Set {
	t.Helper()
	set, err := mockdata.New(config.MockData{Adapters: active}, mail.MockAdapter)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// Scenario: Account email: The mock sender stores the mail
// Scenario: Account email: Without the mock a mail is dead-lettered
func TestSelectSender(t *testing.T) {
	m := mail.Message{UserID: "user-1", To: "an@example.com", Subject: "s", Body: testToken}
	mock := &recordingSender{}
	if err := mail.SelectSender(adapters(t, "mail"), mock).Send(context.Background(), m); err != nil || len(mock.sent) != 1 || mock.sent[0] != m {
		t.Fatalf("mock: err %v, sent %d", err, len(mock.sent))
	}
	err := mail.SelectSender(adapters(t, ""), mock).Send(context.Background(), m)
	if !errors.Is(err, mail.ErrNoSender) || len(mock.sent) != 1 {
		t.Fatalf("no mock: err %v, sent %d", err, len(mock.sent))
	}
	if strings.Contains(err.Error(), "example.com") || strings.Contains(err.Error(), testToken) {
		t.Fatalf("the error leaks the mail: %v", err)
	}
}
