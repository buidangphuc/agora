package storetest

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

// InMemoryUserRepository is a fake store for tests.
type InMemoryUserRepository struct {
	mu       sync.RWMutex
	byID     map[string]store.User
	tokens   map[string]store.PasswordResetToken
	throttle map[string]store.LoginThrottle

	sessions *InMemorySessionRepository

	// Permissions holds the group permissions of a user id.
	Permissions map[string][]string

	Stats      store.AccountStats
	StatsFrom  time.Time
	StatsWeeks int
}

func (r *InMemoryUserRepository) AccountStats(_ context.Context, from time.Time, weeks int) (store.AccountStats, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.StatsFrom, r.StatsWeeks = from, weeks
	return r.Stats, nil
}

// AttachSessions links this twin with a session twin (shared sessions, outbox and
// the CreateSession status gate). Lock order is always users then sessions.
func (r *InMemoryUserRepository) AttachSessions(s *InMemorySessionRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions = s
	s.users = r
}

func NewInMemoryUserRepository() *InMemoryUserRepository {
	return &InMemoryUserRepository{
		byID:     make(map[string]store.User),
		tokens:   make(map[string]store.PasswordResetToken),
		throttle: make(map[string]store.LoginThrottle),
	}
}

func (r *InMemoryUserRepository) Create(_ context.Context, u store.User) (store.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, login := range []store.LoginID{{Phone: u.Phone}, {Email: strings.ToLower(u.Email)}} {
		if _, ok := r.find(login); ok {
			return store.User{}, store.ErrConflict
		}
	}
	if u.Status == "" {
		u.Status = store.StatusActive
	}
	r.byID[u.ID] = u
	return u, nil
}

func (r *InMemoryUserRepository) CreateRegistered(ctx context.Context, u store.User, referralCode string, enqueue store.RegisteredEnqueueFn) (store.User, error) {
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now()
	}
	out, err := r.Create(ctx, u)
	if err != nil {
		return store.User{}, err
	}
	if _, err := enqueue(store.Registration{UserID: out.ID, ReferralCode: referralCode, RegisteredAt: out.CreatedAt}); err != nil {
		return store.User{}, err
	}
	return out, nil
}

func (r *InMemoryUserRepository) find(login store.LoginID) (store.User, bool) {
	for _, u := range r.byID {
		if (login.Phone != "" && u.Phone == login.Phone) || (login.Email != "" && strings.ToLower(u.Email) == login.Email) {
			return u, true
		}
	}
	return store.User{}, false
}

func (r *InMemoryUserRepository) GetByLogin(_ context.Context, login store.LoginID) (store.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.find(login)
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return u, nil
}

func (r *InMemoryUserRepository) SetDisplayName(_ context.Context, userID, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.byID[userID]
	if !ok || u.Status == store.StatusDeleted {
		return store.ErrNotFound
	}
	u.DisplayName = name
	r.store(u)
	return nil
}

func (r *InMemoryUserRepository) LoginBlockedUntil(_ context.Context, key []byte) (time.Time, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.throttle[string(key)].BlockedUntil, nil
}

func (r *InMemoryUserRepository) RecordLoginFailure(_ context.Context, key []byte, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.throttle[string(key)] = r.throttle[string(key)].Failed(now)
	return nil
}

func (r *InMemoryUserRepository) ClearLoginFailures(_ context.Context, keys ...[]byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, key := range keys {
		delete(r.throttle, string(key))
	}
	return nil
}

func (r *InMemoryUserRepository) KnownLoginIP(_ context.Context, login store.LoginID, ip string, since time.Time) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.find(login)
	if !ok || ip == "" || r.sessions == nil {
		return false, nil
	}
	r.sessions.mu.RLock()
	defer r.sessions.mu.RUnlock()
	for _, e := range r.sessions.logins {
		if e.UserID == u.ID && e.Success && e.IP == ip && !e.CreatedAt.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func (r *InMemoryUserRepository) ListExpiredSuspensions(_ context.Context, now time.Time, after store.DueSuspension, limit int) ([]store.DueSuspension, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var due []store.DueSuspension
	for _, u := range r.byID {
		if u.Status != store.StatusSuspended || u.StatusUntil.IsZero() || u.StatusUntil.After(now) {
			continue
		}
		if u.StatusUntil.After(after.Until) || (u.StatusUntil.Equal(after.Until) && u.ID > after.ID) {
			due = append(due, store.DueSuspension{ID: u.ID, Until: u.StatusUntil})
		}
	}
	sort.Slice(due, func(i, j int) bool {
		if !due[i].Until.Equal(due[j].Until) {
			return due[i].Until.Before(due[j].Until)
		}
		return due[i].ID < due[j].ID
	})
	return due[:min(limit, len(due))], nil
}

func (r *InMemoryUserRepository) GetByID(_ context.Context, id string) (store.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.byID[id]
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return u, nil
}

func (r *InMemoryUserRepository) StaffPermissions(_ context.Context, userID string) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Permissions[userID], nil
}

func (r *InMemoryUserRepository) GetByIDs(_ context.Context, ids []string) ([]store.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]store.User, 0, len(ids))
	for _, id := range ids {
		if u, ok := r.byID[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (r *InMemoryUserRepository) UpdatePassword(_ context.Context, userID, checkedHash, newPasswordHash, keepSessionID string, revoke store.EnqueueFn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.byID[userID]
	if !ok || u.Status == store.StatusDeleted {
		return store.ErrNotFound
	}
	if u.PasswordHash != checkedHash {
		return store.ErrPasswordChanged
	}
	return r.commitPassword(u, newPasswordHash, keepSessionID, revoke)
}

func (r *InMemoryUserRepository) ResetPassword(_ context.Context, tokenHash, newPasswordHash string, now time.Time, revoke store.EnqueueFn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tokens[tokenHash]
	if !ok {
		return store.ErrTokenNotFound
	}
	if t.Used {
		return store.ErrTokenAlreadyUsed
	}
	if now.After(t.ExpiresAt) {
		return store.ErrTokenExpired
	}
	u, ok := r.byID[t.UserID]
	if !ok {
		return store.ErrTokenNotFound
	}
	return r.commitPassword(u, newPasswordHash, "", revoke)
}

func (r *InMemoryUserRepository) commitPassword(u store.User, newPasswordHash, keepSessionID string, revoke store.EnqueueFn) error {
	var rows []store.OutboxRow
	revoked := map[string]store.Session{}
	if r.sessions != nil {
		r.sessions.mu.Lock()
		defer r.sessions.mu.Unlock()
		var live []store.Session
		for _, s := range r.sessions.sessions {
			if s.UserID == u.ID && !s.Revoked && s.ID != keepSessionID {
				live = append(live, s)
			}
		}
		sort.Slice(live, func(i, j int) bool {
			if !live[i].CreatedAt.Equal(live[j].CreatedAt) {
				return live[i].CreatedAt.Before(live[j].CreatedAt)
			}
			return live[i].ID < live[j].ID
		})
		for _, s := range live {
			if r.sessions.FailOutbox {
				return fmt.Errorf("outbox write failed")
			}
			s.Revoked = true
			s.RefreshHash, s.PrevRefreshHash = "", ""
			row, err := revoke(s)
			if err != nil {
				return fmt.Errorf("build revoke event: %w", err)
			}
			rows = append(rows, row)
			revoked[s.ID] = s
		}
	}
	for h, tok := range r.tokens {
		if tok.UserID == u.ID && !tok.Used {
			tok.Used = true
			r.tokens[h] = tok
		}
	}
	u.PasswordHash = newPasswordHash
	u.MustChangePassword = false
	r.store(u)
	if r.sessions != nil {
		for id, s := range revoked {
			r.sessions.sessions[id] = s
		}
		r.sessions.outbox = append(r.sessions.outbox, rows...)
	}
	return nil
}

func (r *InMemoryUserRepository) CreateResetToken(_ context.Context, token store.PasswordResetToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens[token.TokenHash] = token
	return nil
}

func (r *InMemoryUserRepository) GetResetToken(_ context.Context, tokenHash string) (store.PasswordResetToken, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	token, ok := r.tokens[tokenHash]
	if !ok {
		return store.PasswordResetToken{}, store.ErrTokenNotFound
	}
	return token, nil
}

func (r *InMemoryUserRepository) store(u store.User) {
	r.byID[u.ID] = u
}

// ListUsers is the twin of PostgresUserRepository.ListUsers.
func (r *InMemoryUserRepository) ListUsers(_ context.Context, f store.UserFilter, cursor string, limit int) ([]store.User, string, error) {
	limit = clampListLimit(limit)
	createdAt, id, err := store.ParseUserCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	before := func(u store.User, at time.Time, id string) bool {
		return u.CreatedAt.Before(at) || (u.CreatedAt.Equal(at) && u.ID < id)
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	found, _ := r.find(f.Login)
	var all []store.User
	for _, u := range r.byID {
		if f.Query != "" && u.ID != f.Query && u.ID != found.ID && !strings.HasPrefix(strings.ToLower(u.DisplayName), strings.ToLower(f.Query)) {
			continue
		}
		if f.Status != "" && u.Status != f.Status {
			continue
		}
		if cursor != "" && !before(u, createdAt, id) {
			continue
		}
		all = append(all, u)
	}
	sort.Slice(all, func(i, j int) bool { return before(all[j], all[i].CreatedAt, all[i].ID) })
	if len(all) > limit {
		return all[:limit], store.UserCursor(all[limit-1]), nil
	}
	return all, "", nil
}

// SetStatus applies a status change. Non-active targets revoke every live session
// (one revoke event each), then one status event is built last. Nothing is
// committed unless every builder succeeds.
func (r *InMemoryUserRepository) SetStatus(_ context.Context, userID, status, reason string, until, now time.Time, revoke store.EnqueueFn, changed store.StatusEnqueueFn) (store.StatusResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.byID[userID]
	if !ok {
		return store.StatusResult{}, store.ErrNotFound
	}
	prev := u.Status
	if prev == store.StatusDeleted {
		return store.StatusResult{}, store.ErrUserErased
	}
	var rows []store.OutboxRow
	revokedSessions := map[string]store.Session{}
	if r.sessions != nil {
		r.sessions.mu.Lock()
		defer r.sessions.mu.Unlock()
		if status != store.StatusActive {
			var live []store.Session
			for _, s := range r.sessions.sessions {
				if s.UserID == userID && !s.Revoked {
					live = append(live, s)
				}
			}
			sort.Slice(live, func(i, j int) bool {
				if !live[i].CreatedAt.Equal(live[j].CreatedAt) {
					return live[i].CreatedAt.Before(live[j].CreatedAt)
				}
				return live[i].ID < live[j].ID
			})
			for _, s := range live {
				s.Revoked = true
				s.RefreshHash, s.PrevRefreshHash = "", ""
				row, err := revoke(s)
				if err != nil {
					return store.StatusResult{}, fmt.Errorf("build revoke event: %w", err)
				}
				rows = append(rows, row)
				revokedSessions[s.ID] = s
			}
		}
	}
	u.Status, u.StatusReason, u.StatusUntil, u.StatusChangedAt = status, reason, until, now
	row, err := changed(store.StatusChange{UserID: userID, PreviousStatus: prev, Status: status, Reason: reason, Until: until, ChangedAt: now})
	if err != nil {
		return store.StatusResult{}, fmt.Errorf("build status event: %w", err)
	}
	rows = append(rows, row)
	if r.sessions != nil {
		for id, s := range revokedSessions {
			r.sessions.sessions[id] = s
		}
		r.sessions.outbox = append(r.sessions.outbox, rows...)
	}
	r.store(u)
	return store.StatusResult{User: u, SessionsRevoked: len(revokedSessions)}, nil
}

// LiftExpiredSuspension returns a suspended user whose until has passed to active.
func (r *InMemoryUserRepository) LiftExpiredSuspension(_ context.Context, userID string, now time.Time, changed store.StatusEnqueueFn) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.byID[userID]
	if !ok || u.Status != store.StatusSuspended || u.StatusUntil.IsZero() || u.StatusUntil.After(now) {
		return false, nil
	}
	row, err := changed(store.StatusChange{UserID: userID, PreviousStatus: store.StatusSuspended, Status: store.StatusActive, ChangedAt: now})
	if err != nil {
		return false, fmt.Errorf("build status event: %w", err)
	}
	u.Status, u.StatusReason, u.StatusUntil, u.StatusChangedAt = store.StatusActive, "", time.Time{}, now
	if r.sessions != nil {
		r.sessions.mu.Lock()
		r.sessions.outbox = append(r.sessions.outbox, row)
		r.sessions.mu.Unlock()
	}
	r.store(u)
	return true, nil
}

var (
	_ store.UserRepository = (*InMemoryUserRepository)(nil)
	_ store.ProfileReader  = (*InMemoryUserRepository)(nil)
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

func clampListLimit(n int) int {
	if n <= 0 {
		return defaultListLimit
	}
	if n > maxListLimit {
		return maxListLimit
	}
	return n
}
