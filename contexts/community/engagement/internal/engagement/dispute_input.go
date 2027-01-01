package engagement

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	maxDisputeIDRunes     = 64
	maxDisputeReasonRunes = 1000
	maxEvidenceLinks      = 10
	maxEvidenceLinkRunes  = 500
)

var (
	ErrEmptyReturnID        = errors.New("return_id is required")
	ErrDisputeIDTooLong     = errors.New("order_id and return_id must be at most 64 characters")
	ErrDisputeReasonTooLong = errors.New("reason must be at most 1000 characters")
	ErrTooManyEvidenceLinks = errors.New("at most 10 evidence_urls are allowed")
	ErrEvidenceLinkInvalid  = errors.New("evidence_urls must be http or https addresses of at most 500 characters")
	ErrDisputeTextInvalid   = errors.New("text must be valid UTF-8 without NUL characters")
)

type DisputeInput struct {
	OrderID, ReturnID, BuyerID, Reason string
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
	case in.Reason == "":
		return DisputeInput{}, ErrEmptyReason
	case utf8.RuneCountInString(in.Reason) > maxDisputeReasonRunes:
		return DisputeInput{}, ErrDisputeReasonTooLong
	}
	links := make([]string, 0, len(in.EvidenceURLs))
	for _, link := range in.EvidenceURLs {
		if link = strings.TrimSpace(link); link != "" {
			links = append(links, link)
		}
	}
	if len(links) > maxEvidenceLinks {
		return DisputeInput{}, ErrTooManyEvidenceLinks
	}
	for _, link := range links {
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
			utf8.RuneCountInString(link) > maxEvidenceLinkRunes {
			return DisputeInput{}, ErrEvidenceLinkInvalid
		}
	}
	in.EvidenceURLs = links
	return in, nil
}
