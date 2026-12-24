package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
)

type MockMails struct{ q Querier }

func NewMockMails(q Querier) *MockMails { return &MockMails{q: q} }

func (s *MockMails) Send(ctx context.Context, m mail.Message) error {
	if _, err := s.q.Exec(ctx, `INSERT INTO mock_mails (id, user_id, to_address, subject, body) VALUES ($1, $2, $3, $4, $5)`,
		uuid.NewString(), m.UserID, m.To, m.Subject, m.Body); err != nil {
		return fmt.Errorf("store mock mail: %w", err)
	}
	return nil
}

func (s *MockMails) Purge(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.q.Exec(ctx, `DELETE FROM mock_mails WHERE created_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("purge mock mails: %w", err)
	}
	return tag.RowsAffected(), nil
}

var _ mail.Sender = (*MockMails)(nil)
