package identity

import (
	"context"
	"errors"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

type suspensionLister interface {
	ListExpiredSuspensions(ctx context.Context, now time.Time, after store.DueSuspension, limit int) ([]store.DueSuspension, error)
}

func (s *AuthService) LiftExpiredSuspensions(ctx context.Context, now time.Time, batch int) (int, error) {
	lister, canList := s.repo.(suspensionLister)
	writer, canWrite := s.repo.(statusWriter)
	if !canList || !canWrite {
		return 0, errors.New("user repository does not support suspension lift")
	}
	var (
		after  store.DueSuspension
		lifted int
		errs   []error
	)
	for {
		due, err := lister.ListExpiredSuspensions(ctx, now, after, batch)
		if err != nil {
			return lifted, errors.Join(append(errs, err)...)
		}
		for _, d := range due {
			ok, err := writer.LiftExpiredSuspension(ctx, d.ID, now, s.statusEvent(ctx, reasonSuspensionExpired))
			if err != nil {
				errs = append(errs, err)
			} else if ok {
				lifted++
			}
		}
		if len(due) < batch || ctx.Err() != nil {
			return lifted, errors.Join(errs...)
		}
		after = due[len(due)-1]
	}
}
