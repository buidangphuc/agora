package rpc

import (
	"context"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/pagination"
	commonv1 "github.com/buidangphuc/team-engagement/generated/platform/common/v1"
	engagementv1 "github.com/buidangphuc/team-engagement/generated/platform/engagement/v1"
	"github.com/buidangphuc/team-engagement/internal/store"
)

func (h *Handler) AskQuestion(
	ctx context.Context, req *engagementv1.AskQuestionRequest,
) (*engagementv1.AskQuestionResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	if req.GetQuestionText() == "" {
		return nil, status.Error(codes.InvalidArgument, "question_text is required")
	}

	q, err := h.qaSvc.AskQuestion(ctx, req.GetListingId(), userID(ctx), req.GetQuestionText())
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.AskQuestionResponse{
		Question: toWireQuestion(q),
	}, nil
}

func (h *Handler) AnswerQuestion(
	ctx context.Context, req *engagementv1.AnswerQuestionRequest,
) (*engagementv1.AnswerQuestionResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetQuestionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "question_id is required")
	}
	if req.GetAnswerText() == "" {
		return nil, status.Error(codes.InvalidArgument, "answer_text is required")
	}

	isShopReply := false
	if req.GetIsShopReply() {
		q, err := h.qaSvc.GetQuestion(ctx, req.GetQuestionId())
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		owner, found, err := h.repo.ListingSeller(ctx, q.ListingID)
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		isShopReply = found && owner == userID(ctx)
	}

	ans, err := h.qaSvc.AnswerQuestion(ctx, req.GetQuestionId(), userID(ctx), req.GetAnswerText(), isShopReply)
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.AnswerQuestionResponse{
		Answer: toWireAnswer(ans),
	}, nil
}

func (h *Handler) ListQuestionsByListing(
	ctx context.Context, req *engagementv1.ListQuestionsByListingRequest,
) (*engagementv1.ListQuestionsByListingResponse, error) {
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}

	offset := 0
	if c := req.GetPage().GetCursor(); c != "" {
		n, err := strconv.Atoi(c)
		if err != nil || n < 0 {
			return nil, status.Error(codes.InvalidArgument, "invalid page cursor")
		}
		offset = n
	}
	pageSize := pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100)

	questions, total, err := h.qaSvc.ListQuestionsByListing(ctx, req.GetListingId(), offset, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	wireQuestions := make([]*engagementv1.ProductQuestion, 0, len(questions))
	for _, q := range questions {
		wireQuestions = append(wireQuestions, toWireQuestion(q))
	}

	nextCursor := ""
	if next := offset + len(questions); int64(next) < total && len(questions) > 0 {
		nextCursor = strconv.Itoa(next)
	}

	return &engagementv1.ListQuestionsByListingResponse{
		Questions: wireQuestions,
		Page: &commonv1.PageResponse{
			NextCursor: nextCursor,
			Total:      total,
		},
	}, nil
}

func toWireQuestion(q store.ProductQuestion) *engagementv1.ProductQuestion {
	answers := make([]*engagementv1.ProductAnswer, 0, len(q.Answers))
	for _, a := range q.Answers {
		answers = append(answers, toWireAnswer(a))
	}
	return &engagementv1.ProductQuestion{
		Id:           q.ID,
		ListingId:    q.ListingID,
		UserId:       q.UserID,
		QuestionText: q.QuestionText,
		Answers:      answers,
		CreatedAt:    timestamppb.New(q.CreatedAt),
	}
}

func toWireAnswer(a store.ProductAnswer) *engagementv1.ProductAnswer {
	return &engagementv1.ProductAnswer{
		Id:          a.ID,
		QuestionId:  a.QuestionID,
		UserId:      a.UserID,
		AnswerText:  a.AnswerText,
		IsShopReply: a.IsShopReply,
		CreatedAt:   timestamppb.New(a.CreatedAt),
	}
}
