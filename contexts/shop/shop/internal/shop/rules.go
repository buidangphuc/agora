package shop

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

var ErrInvalid = errors.New("invalid")

type Status int

const (
	StatusActive Status = iota + 1
	StatusClosed
	StatusSuspended
)

const (
	ThemeDefault = "default"
	ThemeDark    = "dark"
	ThemeFestive = "festive"
)

type Shop struct {
	ID            string
	OwnerID       string
	Name          string
	Slug          string
	ClosedByOwner bool
	Suspended     bool
	SuspendReason string
	Province      identityv1.Province
	WardCode      string
	Tagline       string
	BannerKey     string
	Theme         string
	Version       int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (s Shop) Status() Status {
	switch {
	case s.Suspended:
		return StatusSuspended
	case s.ClosedByOwner:
		return StatusClosed
	}
	return StatusActive
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var reservedSlugs = map[string]bool{
	"admin": true, "api": true, "shop": true, "shops": true, "new": true, "edit": true, "seller": true,
	"buyer": true, "agora": true, "support": true, "help": true, "login": true, "settings": true,
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

func text(field, value string, min, max int) (string, error) {
	v := strings.TrimSpace(value)
	if n := utf8.RuneCountInString(v); !utf8.ValidString(v) || n < min || n > max {
		return "", invalid("%s must have %d to %d characters", field, min, max)
	}
	if strings.ContainsFunc(v, unicode.IsControl) {
		return "", invalid("%s must not have control characters", field)
	}
	return v, nil
}

func Name(v string) (string, error) { return text("name", v, 1, 80) }

func Tagline(v string) (string, error) { return text("tagline", v, 0, 120) }

func SuspendReason(v string) (string, error) { return text("reason", v, 1, 500) }

func CheckSlug(slug string) error {
	if len(slug) < 3 || len(slug) > 40 || !slugPattern.MatchString(slug) {
		return invalid("slug must be 3 to 40 characters of a-z, 0-9 and single hyphens inside")
	}
	if _, err := uuid.Parse(slug); err == nil {
		return invalid("slug must not have the form of an id")
	}
	if reservedSlugs[slug] {
		return invalid("slug is reserved")
	}
	return nil
}

func DefaultSlug(shopID string) string {
	hex := strings.ReplaceAll(shopID, "-", "")
	return "shop-" + hex[:min(12, len(hex))]
}

func CheckPlace(p identityv1.Province, ward string) error {
	if !adminunits.HasProvince(p) {
		return invalid("unknown province")
	}
	if !adminunits.HasWard(p, ward) {
		return invalid("the ward is not of this province")
	}
	return nil
}

func CheckBannerKey(shopID, key string) error {
	if key == "" {
		return nil
	}
	name, own := strings.CutPrefix(key, shopID+"/")
	if !own || name == "" || strings.ContainsAny(name, "/?#") || strings.ContainsFunc(name, unicode.IsControl) {
		return invalid("the banner is not an image of this shop")
	}
	return nil
}

const UploadLinkTTL = 15 * time.Minute
