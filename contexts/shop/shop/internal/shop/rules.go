package shop

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/textcheck"
)

var ErrInvalid = errors.New("invalid")

const (
	MaxName        = 80
	MaxTagline     = 120
	MaxSuspendNote = 500
	MinSlug        = 3
	MaxSlug        = 40
	MaxBannerBytes = 10 << 20
)

var (
	ErrNameLength            = invalid("name must have 1 to %d characters", MaxName)
	ErrNameCharacters        = invalid("name must not have control characters")
	ErrNameRefused           = invalid("name must not hold contact details or a refused word")
	ErrTaglineLength         = invalid("tagline must have at most %d characters", MaxTagline)
	ErrTaglineCharacters     = invalid("tagline must not have control characters")
	ErrTaglineRefused        = invalid("tagline must not hold contact details or a refused word")
	ErrSlugForm              = invalid("slug must be %d to %d characters of a-z, 0-9 and single hyphens inside", MinSlug, MaxSlug)
	ErrSlugLikeID            = invalid("slug must not have the form of an id")
	ErrSlugReserved          = invalid("slug is reserved")
	ErrProvinceUnknown       = invalid("unknown province")
	ErrWardNotInProvince     = invalid("the ward is not of this province")
	ErrBannerNotOfShop       = invalid("the banner is not an image of this shop")
	ErrBannerType            = invalid("a banner is a JPEG, PNG or WebP image")
	ErrBannerSize            = invalid("a banner has at most %d bytes", MaxBannerBytes)
	ErrSuspendCodeRequired   = invalid("a suspension needs a reason code")
	ErrSuspendNoteRequired   = invalid("the reason other needs a note")
	ErrSuspendNoteLength     = invalid("the note must have at most %d characters", MaxSuspendNote)
	ErrSuspendNoteCharacters = invalid("the note must not have control characters")
)

type SuspendCode string

const (
	SuspendProhibitedGoods    SuspendCode = "prohibited_goods"
	SuspendCounterfeit        SuspendCode = "counterfeit"
	SuspendFraud              SuspendCode = "fraud"
	SuspendUndeliveredOrders  SuspendCode = "undelivered_orders"
	SuspendComplaints         SuspendCode = "complaints"
	SuspendIdentityUnverified SuspendCode = "identity_unverified"
	SuspendOther              SuspendCode = "other"
)

var SuspendCodes = []SuspendCode{
	SuspendProhibitedGoods, SuspendCounterfeit, SuspendFraud, SuspendUndeliveredOrders,
	SuspendComplaints, SuspendIdentityUnverified, SuspendOther,
}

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
	SuspendCode   SuspendCode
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

func text(value string, atLeast, atMost int, length, characters error) (string, error) {
	v := strings.TrimSpace(value)
	if n := utf8.RuneCountInString(v); !utf8.ValidString(v) || n < atLeast || n > atMost {
		return "", length
	}
	if strings.ContainsFunc(v, unicode.IsControl) {
		return "", characters
	}
	return v, nil
}

func screened(v string, err, refused error) (string, error) {
	if err == nil && textcheck.Refused(v) {
		return "", refused
	}
	return v, err
}

func Name(v string) (string, error) {
	v, err := text(v, 1, MaxName, ErrNameLength, ErrNameCharacters)
	return screened(v, err, ErrNameRefused)
}

func Tagline(v string) (string, error) {
	v, err := text(v, 0, MaxTagline, ErrTaglineLength, ErrTaglineCharacters)
	return screened(v, err, ErrTaglineRefused)
}

func Suspension(code SuspendCode, note string) (string, error) {
	if !slices.Contains(SuspendCodes, code) {
		return "", ErrSuspendCodeRequired
	}
	note, err := text(note, 0, MaxSuspendNote, ErrSuspendNoteLength, ErrSuspendNoteCharacters)
	if err == nil && code == SuspendOther && note == "" {
		return "", ErrSuspendNoteRequired
	}
	return note, err
}

func CheckSlug(slug string) error {
	if len(slug) < MinSlug || len(slug) > MaxSlug || !slugPattern.MatchString(slug) {
		return ErrSlugForm
	}
	if _, err := uuid.Parse(slug); err == nil {
		return ErrSlugLikeID
	}
	if reservedSlugs[slug] {
		return ErrSlugReserved
	}
	return nil
}

func DefaultSlug(shopID string) string {
	hex := strings.ReplaceAll(shopID, "-", "")
	return "shop-" + hex[:min(12, len(hex))]
}

func CheckPlace(p identityv1.Province, ward string) error {
	if !adminunits.HasProvince(p) {
		return ErrProvinceUnknown
	}
	if !adminunits.HasWard(p, ward) {
		return ErrWardNotInProvince
	}
	return nil
}

func CheckBannerKey(shopID, key string) error {
	if key == "" {
		return nil
	}
	name, own := strings.CutPrefix(key, shopID+"/")
	if !own || name == "" || strings.ContainsAny(name, "/?#") || strings.ContainsFunc(name, unicode.IsControl) {
		return ErrBannerNotOfShop
	}
	return nil
}

const UploadLinkTTL = 15 * time.Minute
