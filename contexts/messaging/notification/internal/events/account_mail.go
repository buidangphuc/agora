package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

const accountMailRequestedType = "platform.identity.v1.AccountMailRequested"

type MailIssuer interface {
	Issue(ctx context.Context, mailID string) (mail.Issued, error)
}

type redactedError struct {
	msg string
	err error
}

func (e redactedError) Error() string { return e.msg }
func (e redactedError) Unwrap() error { return e.err }

func redact(err error, secrets ...string) error {
	msg := err.Error()
	for _, s := range secrets {
		if s != "" {
			msg = strings.ReplaceAll(msg, s, "[redacted]")
		}
	}
	return redactedError{msg: msg, err: err}
}

func NewAccountMailHandler(issuer MailIssuer, sender mail.Sender, buyerURL string, logger *slog.Logger) consume.Handler {
	logger = orDefault(logger)
	return func(ctx context.Context, r consume.Record) error {
		env, err := decode(r.Value)
		if err != nil {
			return err
		}
		if env.GetType() != accountMailRequestedType {
			return nil
		}
		var ev identityv1.AccountMailRequested
		if err := unmarshal(env.GetPayload(), &ev); err != nil {
			return err
		}
		id := ev.GetMailId()
		if id == "" {
			return consume.Permanent(errMissing("mail_id"))
		}
		issued, err := issuer.Issue(ctx, id)
		if errors.Is(err, mail.ErrNotDeliverable) {
			logger.InfoContext(ctx, "account mail dropped: not deliverable", "mail_id", id)
			return nil
		}
		if err != nil {
			return fmt.Errorf("account mail %s: %w", id, err)
		}
		msg, err := mail.Render(issued, buyerURL)
		if err != nil {
			return consume.Permanent(fmt.Errorf("account mail %s: %w", id, err))
		}
		if err := sender.Send(ctx, msg); err != nil {
			return fmt.Errorf("send account mail %s: %w", id, redact(err, issued.To, issued.Token))
		}
		logger.InfoContext(ctx, "account mail sent", "mail_id", id, "purpose", issued.Purpose.String())
		return nil
	}
}
