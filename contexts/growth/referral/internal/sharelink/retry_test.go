package sharelink_test

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
)

type codeRecorder struct {
	sharelink.Repository
	codes  []string
	answer func(code string) error
}

func (r *codeRecorder) Create(_ context.Context, l *sharelink.ShareLink) (*sharelink.ShareLink, error) {
	r.codes = append(r.codes, l.ShortCode)
	if err := r.answer(l.ShortCode); err != nil {
		return nil, err
	}
	return l, nil
}

func createWith(answer func(r *codeRecorder, code string) error) (*codeRecorder, *sharelink.ShareLink, error) {
	r := &codeRecorder{}
	r.answer = func(code string) error { return answer(r, code) }
	link, err := sharelink.NewService(r).CreateShareLink(context.Background(), "", "listing", "l1", nil)
	return r, link, err
}

func TestCollisionIsRetriedWithANewCode(t *testing.T) {
	r, link, err := createWith(func(r *codeRecorder, code string) error {
		if code == r.codes[0] {
			return sharelink.ErrShortCodeExists
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.codes) != 2 || link.ShortCode != r.codes[1] {
		t.Fatalf("offered codes = %v, stored %q; want the second one stored", r.codes, link.ShortCode)
	}
}

func TestOnlyACollisionIsRetried(t *testing.T) {
	for _, cause := range []error{errors.New("db down"), context.Canceled} {
		r, link, err := createWith(func(*codeRecorder, string) error { return cause })
		if !errors.Is(err, cause) || link != nil {
			t.Errorf("%v: CreateShareLink = %v, %v", cause, link, err)
		}
		if len(r.codes) != 1 {
			t.Errorf("%v: %d attempts, want 1", cause, len(r.codes))
		}
	}
}

func TestRepeatedCollisionsReportTheCollisionAndOfferBase62Codes(t *testing.T) {
	r, _, err := createWith(func(*codeRecorder, string) error { return sharelink.ErrShortCodeExists })
	if !errors.Is(err, sharelink.ErrShortCodeExists) {
		t.Errorf("err = %v, want ErrShortCodeExists", err)
	}
	base62 := regexp.MustCompile(`^[0-9A-Za-z]{7}$`)
	for _, code := range r.codes {
		if !base62.MatchString(code) {
			t.Errorf("code %q is not 7 base62 characters", code)
		}
	}
}
