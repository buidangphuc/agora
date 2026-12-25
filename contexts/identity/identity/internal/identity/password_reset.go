package identity

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

const (
	resetMailTTL       = 15 * time.Minute
	resetQueueSize     = 1000
	maxResetUsername   = 256
	resetAttempts      = 8
	resetRetryDelay    = 100 * time.Millisecond
	resetAttemptBudget = 5 * time.Second
	resetDrainBudget   = 1500 * time.Millisecond
)

var resetMailCap = store.MailCap{Window: time.Hour, Max: 3}

var (
	ErrTooManyResets = errors.New("password reset queue is full")

	errPasswordResetsNotWired = errors.New("identity: password reset queue is not wired")
)

type ResetMailRepository interface {
	CreateResetMail(ctx context.Context, username string, mail store.NewAccountMail, limit store.MailCap) error
}

type resetRequest struct {
	username  string
	requestID string
}

type PasswordResets struct {
	mails  ResetMailRepository
	logger *slog.Logger
	now    func() time.Time
	delay  time.Duration
	queue  chan resetRequest
}

func NewPasswordResets(mails ResetMailRepository, logger *slog.Logger) *PasswordResets {
	if logger == nil {
		logger = slog.Default()
	}
	return &PasswordResets{mails: mails, logger: logger, now: time.Now, delay: resetRetryDelay, queue: make(chan resetRequest, resetQueueSize)}
}

func (p *PasswordResets) WithClock(now func() time.Time) *PasswordResets {
	p.now = now
	return p
}

func (p *PasswordResets) WithRetryDelay(d time.Duration) *PasswordResets {
	p.delay = d
	return p
}

func (p *PasswordResets) Request(ctx context.Context, username string) error {
	if p == nil {
		return errPasswordResetsNotWired
	}
	if len(username) > maxResetUsername || strings.ContainsRune(username, 0) {
		return ErrInvalidInput
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return ErrInvalidInput
	}
	select {
	case p.queue <- resetRequest{username: username, requestID: requestIDFromCtx(ctx)}:
		return nil
	default:
		return ErrTooManyResets
	}
}

func (p *PasswordResets) Run(ctx context.Context) error {
	work, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(resetDrainBudget, cancel) })
	defer stop()
	lost := 0
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case r := <-p.queue:
			if p.handle(work, r) {
				continue
			}
			if ctx.Err() != nil {
				lost++
				continue
			}
			p.dropped(ctx, 1)
		}
	}
	for work.Err() == nil && len(p.queue) > 0 {
		if !p.handle(work, <-p.queue) {
			lost++
		}
	}
	p.dropped(ctx, lost+len(p.queue))
	return ctx.Err()
}

func (p *PasswordResets) handle(ctx context.Context, r resetRequest) bool {
	for attempt := range resetAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(p.delay << (attempt - 1)):
			}
		}
		if ctx.Err() != nil {
			return false
		}
		if p.send(ctx, r) == nil {
			return true
		}
	}
	return false
}

func (p *PasswordResets) send(ctx context.Context, r resetRequest) error {
	ctx, cancel := context.WithTimeout(ctx, resetAttemptBudget)
	defer cancel()
	err := p.mails.CreateResetMail(ctx, r.username, newAccountMail(p.now(), resetMailTTL, r.requestID), resetMailCap)
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrMailCapReached) {
		return nil
	}
	return err
}

func (p *PasswordResets) dropped(ctx context.Context, n int) {
	if n > 0 {
		p.logger.WarnContext(ctx, "password reset requests dropped", "dropped", n)
	}
}
