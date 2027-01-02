package engagement

import (
	"errors"
	"strings"
	"unicode/utf8"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

const maxDisputeIDRunes = 64

var (
	ErrEmptyReturnID        = errors.New("return_id is required")
	ErrDisputeIDTooLong     = errors.New("order_id and return_id must be at most 64 characters")
	ErrDisputeReasonTooLong = errors.New("reason must be at most 1000 characters")
	ErrTooManyEvidence      = errors.New("at most 5 evidence_urls are allowed")
	ErrDisputeCodeRequired  = errors.New("reason_code is required")
	ErrDisputeNoteRequired  = errors.New("reason is required with OTHER")
	ErrDisputeTextInvalid   = errors.New("text must be valid UTF-8 without NUL characters")
)

type DisputeInput struct {
	OrderID, ReturnID, BuyerID, Reason string
	ReasonCode                         engagementv1.DisputeReason
	EvidenceURLs                       []string
}

func CheckDispute(in DisputeInput) (DisputeInput, error) {
	for _, text := range append([]string{in.OrderID, in.ReturnID, in.Reason}, in.EvidenceURLs...) {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return DisputeInput{}, ErrDisputeTextInvalid
		}
	}
	in.OrderID = strings.TrimSpace(in.OrderID)
	in.ReturnID = strings.TrimSpace(in.ReturnID)
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case in.OrderID == "":
		return DisputeInput{}, ErrEmptyOrderID
	case in.ReturnID == "":
		return DisputeInput{}, ErrEmptyReturnID
	case utf8.RuneCountInString(in.OrderID) > maxDisputeIDRunes || utf8.RuneCountInString(in.ReturnID) > maxDisputeIDRunes:
		return DisputeInput{}, ErrDisputeIDTooLong
	case code(in.ReasonCode) == "":
		return DisputeInput{}, ErrDisputeCodeRequired
	case in.ReasonCode == engagementv1.DisputeReason_DISPUTE_REASON_OTHER && in.Reason == "":
		return DisputeInput{}, ErrDisputeNoteRequired
	case utf8.RuneCountInString(in.Reason) > MaxDisputeReasonRunes:
		return DisputeInput{}, ErrDisputeReasonTooLong
	}
	links := make([]string, 0, len(in.EvidenceURLs))
	for _, link := range in.EvidenceURLs {
		if link = strings.TrimSpace(link); link != "" {
			links = append(links, link)
		}
	}
	if err := checkPictures(links, ErrTooManyEvidence); err != nil {
		return DisputeInput{}, err
	}
	in.EvidenceURLs = links
	return in, nil
}
