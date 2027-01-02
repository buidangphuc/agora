package engagement_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "engagement", map[string]testkit.FieldLimit{
		"question":           {Max: engagement.MaxQuestionRunes, Unit: "characters"},
		"answer":             {Max: engagement.MaxAnswerRunes, Unit: "characters"},
		"review_comment":     {Max: engagement.MaxReviewCommentRunes, Unit: "characters"},
		"review_reply":       {Max: engagement.MaxReplyRunes, Unit: "characters"},
		"moderation_note":    {Max: engagement.MaxModerationNoteRunes, Unit: "characters"},
		"dispute_reason":     {Max: engagement.MaxDisputeReasonRunes, Unit: "characters"},
		"dispute_resolution": {Max: engagement.MaxResolutionRunes, Unit: "characters"},
		"report_note":        {Max: engagement.MaxReportNoteRunes, Unit: "characters"},
		"collection_name":    {Max: engagement.MaxCollectionNameRunes, Unit: "characters"},
		"pictures":           {Max: engagement.MaxPictures, Unit: "items"},
		"picture_size":       {Max: engagement.MaxPictureBytes, Unit: "bytes"},
	})
}
