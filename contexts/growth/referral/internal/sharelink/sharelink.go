// This file holds the share-link use case: minting a short code for a target
// (with UTM + synthesized Open Graph preview metadata) and resolving a short
// code back to its target while counting the click. It mirrors the notification
// service's layering — validate here, persist in the repository; the short-code
// alphabet and OG defaults are the only domain specifics.
package sharelink

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"
	"unicode/utf8"

	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// Validation errors, mapped to InvalidArgument by the handler.
var (
	ErrEmptyTargetType = errors.New("target_type is required")
	ErrEmptyTargetID   = errors.New("target_id is required")
	ErrEmptyShortCode  = errors.New("short_code is required")

	ErrInvalidTargetType = errors.New("target_type is not supported")
	ErrTargetIDTooLong   = errors.New("target_id is too long")
	ErrInvalidUTM        = errors.New("utm is invalid")
)

const (
	maxTargetIDRunes = 128
	maxUTMKeys       = 10
	maxUTMKeyRunes   = 32
	maxUTMValueRunes = 128
)

func targetName(targetType string) (string, bool) {
	kind, _ := enumtext.Parse[sharingv1.ShareTargetType](targetType)
	switch kind {
	case sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING:
		return "sản phẩm", true
	case sharingv1.ShareTargetType_SHARE_TARGET_TYPE_SHOP:
		return "gian hàng", true
	case sharingv1.ShareTargetType_SHARE_TARGET_TYPE_SELLER:
		return "người bán", true
	case sharingv1.ShareTargetType_SHARE_TARGET_TYPE_REFERRAL:
		return "lời mời", true
	}
	return "", false
}

func validateTarget(targetType, targetID string, utm map[string]string) error {
	if targetType == "" {
		return ErrEmptyTargetType
	}
	if targetID == "" {
		return ErrEmptyTargetID
	}
	if _, ok := targetName(targetType); !ok {
		return ErrInvalidTargetType
	}
	if utf8.RuneCountInString(targetID) > maxTargetIDRunes {
		return ErrTargetIDTooLong
	}
	if len(utm) > maxUTMKeys {
		return ErrInvalidUTM
	}
	for k, v := range utm {
		if utf8.RuneCountInString(k) > maxUTMKeyRunes || utf8.RuneCountInString(v) > maxUTMValueRunes {
			return ErrInvalidUTM
		}
	}
	return nil
}

var (
	ErrShareLinkNotFound = errors.New("share link not found")
	ErrShortCodeExists   = errors.New("short code already exists")
	ErrUserErased        = errors.New("user is erased")
	ErrInviteLink        = errors.New("an invite link cannot be deleted")
)

type ShareLink struct {
	ShortCode     string
	TargetType    string
	TargetID      string
	CreatedBy     string
	UTM           map[string]string
	OgTitle       string
	OgDescription string
	OgImageURL    string
	ClickCount    int64
	CreatedAt     time.Time
	DedupeKey     string
}

type Repository interface {
	Create(ctx context.Context, link *ShareLink) (*ShareLink, error)
	Resolve(ctx context.Context, shortCode string) (*ShareLink, error)
	ListByCreator(ctx context.Context, userID string, limit, offset int) ([]*ShareLink, error)
	Delete(ctx context.Context, userID, shortCode string) error
}

const (
	// base62Alphabet is the short-code alphabet: URL-safe, case-sensitive.
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	// shortCodeLen is the number of base62 characters in a generated code
	// (~62^7 ≈ 3.5e12 space — ample headroom against collisions).
	shortCodeLen = 7
	// createMaxAttempts bounds the collision-retry loop when minting a code.
	createMaxAttempts = 5
)

// Service is the share-link use-case boundary.
type Service struct {
	repo Repository
	// randCode is injectable so tests can force a collision; production uses
	// the crypto/rand-backed generator.
	randCode func() (string, error)
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, randCode: randBase62}
}

// CreateShareLink mints a short code for the given target, stamps the UTM map and
// a synthesized OG preview, and stores it, or returns the link that the same creator
// already has for this target and UTM map. target_type/target_id are required;
// utm may be nil (stored as empty). createdBy is the authenticated principal id
// ("" for anonymous callers); the link itself is a public artifact.
func (s *Service) CreateShareLink(ctx context.Context, createdBy, targetType, targetID string, utm map[string]string) (*ShareLink, error) {
	if err := validateTarget(targetType, targetID, utm); err != nil {
		return nil, err
	}

	if utm == nil {
		utm = map[string]string{}
	}
	title, desc, image := defaultOgMeta(targetType, targetID)
	key := DedupeKey(createdBy, targetType, targetID, utm)
	var lastErr error
	for attempt := 0; attempt < createMaxAttempts; attempt++ {
		code, err := s.randCode()
		if err != nil {
			return nil, err
		}
		link := &ShareLink{
			ShortCode:     code,
			TargetType:    targetType,
			TargetID:      targetID,
			CreatedBy:     createdBy,
			UTM:           utm,
			OgTitle:       title,
			OgDescription: desc,
			OgImageURL:    image,
			DedupeKey:     key,
		}
		stored, err := s.repo.Create(ctx, link)
		if errors.Is(err, ErrShortCodeExists) {
			lastErr = err
			continue // collision — try a fresh code
		}
		if err != nil {
			return nil, err
		}
		return stored, nil
	}
	return nil, fmt.Errorf("could not mint a unique short code after %d attempts: %w", createMaxAttempts, lastErr)
}

// ResolveShareLink looks up a short code, counts the click, and returns the
// target + UTM + OG metadata. Returns ErrShareLinkNotFound for unknown codes.
func (s *Service) ResolveShareLink(ctx context.Context, shortCode string) (*ShareLink, error) {
	if shortCode == "" {
		return nil, ErrEmptyShortCode
	}
	return s.repo.Resolve(ctx, shortCode)
}

// defaultOgMeta synthesizes a Vietnamese Open Graph preview for a target. Real
// title/description/image would be fetched from the owning service; until that
// enrichment is wired we return a deterministic, human-readable placeholder.
func defaultOgMeta(targetType, targetID string) (title, desc, image string) {
	name, _ := targetName(targetType)
	title = fmt.Sprintf("Xem %s #%s trên Batdongsan", name, targetID)
	desc = fmt.Sprintf("Nhấn để xem chi tiết %s này trên Batdongsan.", name)
	image = fmt.Sprintf("https://cdn.batdongsan.com.vn/og/%s/%s.png", targetType, targetID)
	return title, desc, image
}

// randBase62 returns a cryptographically random shortCodeLen-character base62
// string.
func randBase62() (string, error) {
	b := make([]byte, shortCodeLen)
	alphabetLen := big.NewInt(int64(len(base62Alphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", err
		}
		b[i] = base62Alphabet[n.Int64()]
	}
	return string(b), nil
}
