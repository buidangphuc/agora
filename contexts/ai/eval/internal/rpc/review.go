package rpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const (
	maxReviewPage = 100
	defaultReview = 50
	maxReason     = 500
)

func encodeToken(ts time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(ts.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeToken(tok string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil {
		return time.Time{}, "", err
	}
	a, b, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, "", errors.New("bad token")
	}
	ts, err := time.Parse(time.RFC3339Nano, a)
	if err != nil {
		return time.Time{}, "", err
	}
	if _, err := uuid.Parse(b); err != nil {
		return time.Time{}, "", err
	}
	return ts, b, nil
}

func (s *AdminService) ListReviewItems(ctx context.Context, r *evalv1.ListReviewItemsRequest) (*evalv1.ListReviewItemsResponse, error) {
	if _, err := auth.RequireScopes(ctx, scopeAdmin); err != nil {
		return nil, err
	}
	size := int(r.GetPageSize())
	if size < 0 || size > maxReviewPage {
		return nil, status.Error(codes.InvalidArgument, "page_size must be at most 100")
	}
	if size == 0 {
		size = defaultReview
	}
	var after *time.Time
	var afterID string
	if r.GetPageToken() != "" {
		ts, id, err := decodeToken(r.GetPageToken())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid page_token")
		}
		after, afterID = &ts, id
	}
	items, err := s.store.ListReviewItems(ctx, after, afterID, size+1)
	if err != nil {
		return nil, status.Error(codes.Internal, "read review items")
	}
	resp := &evalv1.ListReviewItemsResponse{}
	if len(items) > size {
		items = items[:size]
		last := items[size-1]
		resp.NextPageToken = encodeToken(last.CreatedAt, last.ID)
	}
	for _, it := range items {
		var cards []cardJSON
		if len(it.Cards) > 0 {
			if err := json.Unmarshal(it.Cards, &cards); err != nil {
				return nil, status.Error(codes.Internal, "read cards")
			}
		}
		out := &evalv1.ReviewItem{ItemId: it.ID, Question: it.Question, Answer: it.Answer, CreatedAt: timestamppb.New(it.CreatedAt)}
		for _, c := range cards {
			out.Cards = append(out.Cards, &evalv1.Card{Title: c.Title, Price: c.Price, Currency: c.Currency, ImageUrl: c.ImageURL})
		}
		resp.Items = append(resp.Items, out)
	}
	return resp, nil
}

var rejectReasons = map[evalv1.ReviewRejectReason]code.RejectReason{
	evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_WRONG_FACT: code.RejectWrongFact,
	evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_UNGROUNDED: code.RejectUngrounded,
	evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_UNSAFE:     code.RejectUnsafe,
	evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_OFF_TOPIC:  code.RejectOffTopic,
	evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_TONE:       code.RejectTone,
	evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_OTHER:      code.RejectOther,
}

func (s *AdminService) ResolveReviewItem(ctx context.Context, r *evalv1.ResolveReviewItemRequest) (*evalv1.ResolveReviewItemResponse, error) {
	p, err := auth.RequireScopes(ctx, scopeAdmin)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(r.GetReason())
	rejected, known := rejectReasons[r.GetReasonCode()]
	var verdict code.Verdict
	switch r.GetVerdict() {
	case evalv1.Verdict_VERDICT_PASS:
		verdict = code.VerdictPass
		if r.GetReasonCode() != evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_UNSPECIFIED {
			return nil, refuse(codes.InvalidArgument, "REJECT_REASON_NOT_ALLOWED", "a pass takes no reason code", onField("reason_code"))
		}
	case evalv1.Verdict_VERDICT_FAIL:
		verdict = code.VerdictFail
		if !known {
			return nil, refuse(codes.InvalidArgument, "REJECT_REASON_REQUIRED", "reason code required on fail", onField("reason_code"))
		}
		if rejected == code.RejectOther && note == "" {
			return nil, refuse(codes.InvalidArgument, "REJECT_NOTE_REQUIRED", "reason required for other", onField("reason"))
		}
	default:
		return nil, refuse(codes.InvalidArgument, "VERDICT_REQUIRED", "verdict is required", onField("verdict"))
	}
	if utf8.RuneCountInString(note) > maxReason {
		return nil, refuse(codes.InvalidArgument, "REJECT_NOTE_LENGTH", "reason too long", maxField("reason", maxReason))
	}
	if _, err := uuid.Parse(r.GetItemId()); err != nil {
		return nil, status.Error(codes.NotFound, "review item not found")
	}
	err = s.store.ResolveReviewItem(ctx, r.GetItemId(), p.ID, verdict, rejected, note)
	switch {
	case errors.Is(err, store.ErrReviewNotFound):
		return nil, status.Error(codes.NotFound, "review item not found")
	case errors.Is(err, store.ErrReviewResolved):
		return nil, refuse(codes.FailedPrecondition, "REVIEW_ITEM_RESOLVED", "review item already resolved", nil)
	case err != nil:
		return nil, status.Error(codes.Internal, "resolve review item")
	}
	return &evalv1.ResolveReviewItemResponse{}, nil
}
