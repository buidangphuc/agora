package engagement

import (
	"errors"
	"regexp"
	"strings"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

const (
	MaxQuestionRunes       = 1000
	MaxAnswerRunes         = 1000
	MaxReviewCommentRunes  = 2000
	MaxReplyRunes          = 500
	MaxModerationNoteRunes = 500
	MaxDisputeReasonRunes  = 1000
	MaxResolutionRunes     = 1000
	MaxReportNoteRunes     = 500
	MaxCollectionNameRunes = 80
	MaxPictures            = 5
)

var pictureKey = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|png|webp|gif)$`)

var ErrPictureKeyInvalid = errors.New("pictures must be keys of uploaded pictures")

func checkPictures(keys []string, tooMany error) error {
	if len(keys) > MaxPictures {
		return tooMany
	}
	for _, key := range keys {
		if !pictureKey.MatchString(key) {
			return ErrPictureKeyInvalid
		}
	}
	return nil
}

func code[E enumtext.Enum](value E) string { return strings.ToUpper(enumtext.Of(value)) }
