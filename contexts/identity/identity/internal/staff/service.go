// Package staff holds the rules of staff accounts and their groups.
package staff

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/authz"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	MaxGroupName       = 60
	MaxDescription     = 300
	maxPermissions     = 50
	MaxGroupsPerMember = 20
	MaxDisplayName     = 100
)

var (
	ErrStaffName        = fmt.Errorf("%w: staff name", identity.ErrInvalidInput)
	ErrGroupName        = fmt.Errorf("%w: group name", identity.ErrInvalidInput)
	ErrGroupDescription = fmt.Errorf("%w: group description", identity.ErrInvalidInput)
	ErrTooManyGroups    = fmt.Errorf("%w: too many groups", identity.ErrInvalidInput)
)

// Store is the persistence of staff accounts and groups.
type Store interface {
	GetByLogin(ctx context.Context, login store.LoginID) (store.User, error)
	CreateStaff(ctx context.Context, u store.User, groupIDs []string, actor string, now time.Time, inTx func(context.Context) error) (store.StaffMember, error)
	GetStaff(ctx context.Context, userID string) (store.StaffMember, error)
	EndStaff(ctx context.Context, userID, actorID string, now time.Time, revoke store.EnqueueFn, changed store.StatusEnqueueFn,
		inTx func(ctx context.Context, removed []string) error) (store.StaffMember, int, error)
	RestoreStaff(ctx context.Context, userID, actorID, passwordHash string, now time.Time, changed store.StatusEnqueueFn,
		inTx func(context.Context) error) (store.StaffMember, error)
	ResetStaffPassword(ctx context.Context, userID, actorID, passwordHash string, revoke store.EnqueueFn, inTx func(context.Context) error) (int, error)
	SetOwner(ctx context.Context, userID, actorID string, owner bool, revoke store.EnqueueFn, inTx func(context.Context) error) (store.StaffMember, int, error)
	ListStaff(ctx context.Context, cursor string, limit int) ([]store.StaffMember, string, error)
	SetStaffGroups(ctx context.Context, userID string, groupIDs []string, actor string, now time.Time, revoke store.EnqueueFn,
		inTx func(ctx context.Context, added, removed []string) error) (store.StaffMember, int, error)
	CreateStaffGroup(ctx context.Context, g store.StaffGroup, inTx func(context.Context) error) (store.StaffGroup, error)
	ListStaffGroups(ctx context.Context) ([]store.StaffGroup, error)
	UpdateStaffGroup(ctx context.Context, g store.StaffGroup, actorID string, revoke store.EnqueueFn, inTx store.GroupAuditFn) (store.StaffGroup, int, error)
	ArchiveStaffGroup(ctx context.Context, id, actorID string, now time.Time, revoke store.EnqueueFn, inTx store.GroupAuditFn) (int, error)
}

type Sessions interface {
	SessionRevokedEvent(ctx context.Context, now time.Time) store.EnqueueFn
	StatusChangedEvent(ctx context.Context) store.StatusEnqueueFn
	ClearLoginBackoff(ctx context.Context, userID string)
}

type Service struct {
	store    Store
	gate     *auditx.Gate
	sessions Sessions
}

func NewService(s Store, gate *auditx.Gate, sessions Sessions) *Service {
	return &Service{store: s, gate: gate, sessions: sessions}
}

func (s *Service) audit(ctx context.Context, actorID, action, targetType, targetID string, metadata map[string]string) error {
	ev := auditx.Event{ActorID: actorID, Action: action, TargetType: targetType, TargetID: targetID, Metadata: metadata}
	return s.gate.Do(ctx, ev, func(context.Context) error { return nil })
}

func (s *Service) CreateStaff(ctx context.Context, actorID, identifier, displayName string, groupIDs []string) (store.StaffMember, string, error) {
	login, _ := identity.ParseLoginID(identifier)
	name := strings.TrimSpace(displayName)
	groups := unique(groupIDs)
	switch {
	case login == (store.LoginID{}):
		return store.StaffMember{}, "", identity.ErrInvalidInput
	case !validName(name, MaxDisplayName):
		return store.StaffMember{}, "", ErrStaffName
	case len(groups) > MaxGroupsPerMember:
		return store.StaffMember{}, "", ErrTooManyGroups
	}
	if _, err := s.store.GetByLogin(ctx, login); err == nil {
		return store.StaffMember{}, "", store.ErrConflict
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.StaffMember{}, "", err
	}
	password, hash, err := identity.NewOneTimePassword()
	if err != nil {
		return store.StaffMember{}, "", err
	}
	now := time.Now()
	u := store.User{
		ID: uuid.NewString(), Phone: login.Phone, Email: login.Email, DisplayName: name,
		PasswordHash: hash, Roles: []string{authz.RoleStaff}, MustChangePassword: true,
	}
	if login.Email != "" {
		u.EmailVerifiedAt = now
	}
	member, err := s.store.CreateStaff(ctx, u, groups, actorID, now, func(ctx context.Context) error {
		return s.audit(ctx, actorID, auditx.ActionStaffCreate, auditx.TargetUser, u.ID,
			map[string]string{"role": authz.RoleStaff, "group_ids": strings.Join(groups, ",")})
	})
	if err != nil {
		return store.StaffMember{}, "", err
	}
	return member, password, nil
}

func (s *Service) ListStaff(ctx context.Context, cursor string, limit int) ([]store.StaffMember, string, error) {
	return s.store.ListStaff(ctx, cursor, limit)
}

func (s *Service) GetStaff(ctx context.Context, userID string) (store.StaffMember, error) {
	return s.store.GetStaff(ctx, userID)
}

func (s *Service) EndStaff(ctx context.Context, actorID, userID string) (store.StaffMember, int, error) {
	now := time.Now()
	return s.store.EndStaff(ctx, userID, actorID, now, s.sessions.SessionRevokedEvent(ctx, now), s.sessions.StatusChangedEvent(ctx),
		func(ctx context.Context, removed []string) error {
			return s.audit(ctx, actorID, auditx.ActionStaffEnd, auditx.TargetUser, userID,
				map[string]string{"removed": strings.Join(removed, ",")})
		})
}

func (s *Service) RestoreStaff(ctx context.Context, actorID, userID string) (store.StaffMember, string, error) {
	password, hash, err := identity.NewOneTimePassword()
	if err != nil {
		return store.StaffMember{}, "", err
	}
	member, err := s.store.RestoreStaff(ctx, userID, actorID, hash, time.Now(), s.sessions.StatusChangedEvent(ctx), func(ctx context.Context) error {
		return s.audit(ctx, actorID, auditx.ActionStaffRestore, auditx.TargetUser, userID, nil)
	})
	if err != nil {
		return store.StaffMember{}, "", err
	}
	s.sessions.ClearLoginBackoff(ctx, userID)
	return member, password, nil
}

func (s *Service) ResetPassword(ctx context.Context, actorID, userID string) (string, int, error) {
	if actorID == userID {
		return "", 0, store.ErrOwnPassword
	}
	password, hash, err := identity.NewOneTimePassword()
	if err != nil {
		return "", 0, err
	}
	revoked, err := s.store.ResetStaffPassword(ctx, userID, actorID, hash, s.sessions.SessionRevokedEvent(ctx, time.Now()), func(ctx context.Context) error {
		return s.audit(ctx, actorID, auditx.ActionStaffResetPassword, auditx.TargetUser, userID, nil)
	})
	if err != nil {
		return "", 0, err
	}
	s.sessions.ClearLoginBackoff(ctx, userID)
	return password, revoked, nil
}

func (s *Service) SetOwner(ctx context.Context, actorID, userID string, owner bool) (store.StaffMember, int, error) {
	return s.store.SetOwner(ctx, userID, actorID, owner, s.sessions.SessionRevokedEvent(ctx, time.Now()), func(ctx context.Context) error {
		return s.audit(ctx, actorID, auditx.ActionStaffSetOwner, auditx.TargetUser, userID,
			map[string]string{"owner": strconv.FormatBool(owner)})
	})
}

func (s *Service) SetStaffGroups(ctx context.Context, actorID, userID string, groupIDs []string) (store.StaffMember, int, error) {
	groups := unique(groupIDs)
	if len(groups) > MaxGroupsPerMember {
		return store.StaffMember{}, 0, ErrTooManyGroups
	}
	now := time.Now()
	return s.store.SetStaffGroups(ctx, userID, groups, actorID, now, s.sessions.SessionRevokedEvent(ctx, now),
		func(ctx context.Context, added, removed []string) error {
			return s.audit(ctx, actorID, auditx.ActionStaffSetGroups, auditx.TargetUser, userID,
				map[string]string{"added": strings.Join(added, ","), "removed": strings.Join(removed, ",")})
		})
}

func (s *Service) CreateGroup(ctx context.Context, actorID, name, description string, permissions []string) (store.StaffGroup, error) {
	g, err := groupInput(name, description, permissions)
	if err != nil {
		return store.StaffGroup{}, err
	}
	g.ID, g.CreatedBy, g.CreatedAt = uuid.NewString(), actorID, time.Now()
	return s.store.CreateStaffGroup(ctx, g, func(ctx context.Context) error {
		return s.audit(ctx, actorID, auditx.ActionStaffGroupCreate, auditx.TargetStaffGroup, g.ID,
			map[string]string{"permissions": strings.Join(g.Permissions, ",")})
	})
}

func (s *Service) UpdateGroup(ctx context.Context, actorID, groupID, name, description string, permissions []string) (store.StaffGroup, int, error) {
	g, err := groupInput(name, description, permissions)
	if err != nil {
		return store.StaffGroup{}, 0, err
	}
	g.ID = groupID
	return s.store.UpdateStaffGroup(ctx, g, actorID, s.sessions.SessionRevokedEvent(ctx, time.Now()), s.groupAudit(actorID, auditx.ActionStaffGroupUpdate, groupID))
}

func (s *Service) ArchiveGroup(ctx context.Context, actorID, groupID string) (int, error) {
	now := time.Now()
	return s.store.ArchiveStaffGroup(ctx, groupID, actorID, now, s.sessions.SessionRevokedEvent(ctx, now), s.groupAudit(actorID, auditx.ActionStaffGroupArchive, groupID))
}

func (s *Service) groupAudit(actorID, action, groupID string) store.GroupAuditFn {
	return func(ctx context.Context, added, removed []string, members int) error {
		return s.audit(ctx, actorID, action, auditx.TargetStaffGroup, groupID, map[string]string{
			"added": strings.Join(added, ","), "removed": strings.Join(removed, ","), "members": strconv.Itoa(members),
		})
	}
}

func groupInput(name, description string, permissions []string) (store.StaffGroup, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	wanted := unique(permissions)
	switch {
	case !validName(name, MaxGroupName):
		return store.StaffGroup{}, ErrGroupName
	case !utf8.ValidString(description) || utf8.RuneCountInString(description) > MaxDescription:
		return store.StaffGroup{}, ErrGroupDescription
	case len(wanted) == 0 || len(wanted) > maxPermissions:
		return store.StaffGroup{}, identity.ErrInvalidInput
	}
	for _, p := range wanted {
		view := staffperm.ViewOf(p)
		if !staffperm.Grantable(p) || (view != "" && !slices.Contains(wanted, view)) {
			return store.StaffGroup{}, identity.ErrInvalidInput
		}
	}
	return store.StaffGroup{Name: name, Description: description, Permissions: wanted}, nil
}

func (s *Service) ListGroups(ctx context.Context) ([]store.StaffGroup, error) {
	return s.store.ListStaffGroups(ctx)
}

func unique(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return slices.Compact(out)
}

func validName(name string, limit int) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= limit &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
}
