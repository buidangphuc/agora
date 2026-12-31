package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/upstream"
)

var (
	ErrDeletionPasswordMismatch = errors.New("password does not match")
	ErrObligationsUnavailable   = errors.New("obligations unavailable")
	ErrNoPendingDeletion        = store.ErrNoPendingDeletion

	ErrOpenOrders     = errors.New("open orders")
	ErrOpenReturns    = errors.New("open returns")
	ErrOpenRefunds    = errors.New("open refunds")
	ErrWalletBalance  = errors.New("wallet balance")
	ErrWalletDebt     = errors.New("wallet debt")
	ErrPendingPayouts = errors.New("pending payouts")
)

type DeletionBlockedError struct {
	Blockers []error
}

func (e *DeletionBlockedError) Error() string {
	names := make([]string, len(e.Blockers))
	for i, b := range e.Blockers {
		names[i] = b.Error()
	}
	return "account cannot be deleted while there are: " + strings.Join(names, ", ")
}

type DeletionRepository interface {
	GetByID(ctx context.Context, id string) (store.User, error)
	ScheduleDeletion(ctx context.Context, userID, checkedHash, keepSessionID string, now time.Time, window time.Duration, revoke store.EnqueueFn) (store.DeletionSchedule, error)
	CancelDeletion(ctx context.Context, userID string) error
	DeletionEraseAfter(ctx context.Context, userID string) (time.Time, error)
}

type ObligationSource interface {
	UserObligations(ctx context.Context, userID string) (upstream.UserObligations, error)
	PayoutObligations(ctx context.Context, userID string) (upstream.PayoutObligations, error)
}

type AccountDeletionDeps struct {
	Users       DeletionRepository
	Obligations ObligationSource
	Window      time.Duration
	SessionTTL  time.Duration
	Now         func() time.Time
	Gate        *auditx.Gate
}

type AccountDeletionService struct {
	users       DeletionRepository
	obligations ObligationSource
	window      time.Duration
	sessionTTL  time.Duration
	now         func() time.Time
	gate        *auditx.Gate
}

func NewAccountDeletionService(deps AccountDeletionDeps) *AccountDeletionService {
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	gate := deps.Gate
	if gate == nil {
		gate = auditx.NewGate(nil, nil)
	}
	return &AccountDeletionService{users: deps.Users, obligations: deps.Obligations, window: deps.Window, sessionTTL: deps.SessionTTL, now: now, gate: gate}
}

func (s *AccountDeletionService) Request(ctx context.Context, userID, sessionID, password string) (time.Time, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return time.Time{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return time.Time{}, ErrDeletionPasswordMismatch
	}
	if u.IsWorkAccount() {
		return time.Time{}, store.ErrWorkAccount
	}
	blockers, err := deletionBlockers(ctx, s.obligations, userID)
	if err != nil {
		return time.Time{}, err
	}
	if len(blockers) > 0 {
		return time.Time{}, &DeletionBlockedError{Blockers: blockers}
	}
	now := s.now()
	sch, err := s.users.ScheduleDeletion(ctx, userID, u.PasswordHash, sessionID, now, s.window, sessionRevokedEnqueue(requestIDFromCtx(ctx), now, s.sessionTTL))
	if errors.Is(err, store.ErrPasswordChanged) {
		return time.Time{}, ErrDeletionPasswordMismatch
	}
	if err != nil {
		return time.Time{}, err
	}
	return sch.EraseAfter, nil
}

func deletionBlockers(ctx context.Context, src ObligationSource, userID string) ([]error, error) {
	uo, err := src.UserObligations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("%w: order: %s", ErrObligationsUnavailable, err.Error())
	}
	po, err := src.PayoutObligations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("%w: payment: %s", ErrObligationsUnavailable, err.Error())
	}
	var blockers []error
	if uo.OpenBuyerOrders > 0 || uo.OpenSellerOrders > 0 {
		blockers = append(blockers, ErrOpenOrders)
	}
	if uo.OpenReturns > 0 {
		blockers = append(blockers, ErrOpenReturns)
	}
	if uo.OpenRefunds > 0 {
		blockers = append(blockers, ErrOpenRefunds)
	}
	if po.AvailableBalance != 0 || po.HeldBalance != 0 {
		blockers = append(blockers, ErrWalletBalance)
	}
	if po.DebtBalance > 0 {
		blockers = append(blockers, ErrWalletDebt)
	}
	if po.PendingPayouts > 0 {
		blockers = append(blockers, ErrPendingPayouts)
	}
	return blockers, nil
}

func (s *AccountDeletionService) Cancel(ctx context.Context, userID string) error {
	return s.users.CancelDeletion(ctx, userID)
}

func (s *AccountDeletionService) IsWorkAccount(ctx context.Context, userID string) (bool, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	return u.IsWorkAccount(), nil
}

func (s *AccountDeletionService) Status(ctx context.Context, userID string) (time.Time, error) {
	return s.users.DeletionEraseAfter(ctx, userID)
}

func (s *AccountDeletionService) Audited(ctx context.Context, actorID, action string, fn func(context.Context) error) error {
	ev := auditx.Event{ActorID: actorID, Action: action, TargetType: auditx.TargetUser, TargetID: actorID}
	return s.gate.Do(ctx, ev, fn)
}
