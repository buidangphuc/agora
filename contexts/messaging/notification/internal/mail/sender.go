package mail

import (
	"context"
	"errors"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
)

const MockAdapter = "mail"

var ErrNoSender = consume.Permanent(errors.New("no mail sender is configured"))

type Message struct {
	UserID  string
	To      string
	Subject string
	Body    string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

type noSender struct{}

func (noSender) Send(context.Context, Message) error { return ErrNoSender }

func SelectSender(mocks *mockdata.Set, mock Sender) Sender {
	return mockdata.Select[Sender](mocks, MockAdapter, noSender{}, mock)
}
