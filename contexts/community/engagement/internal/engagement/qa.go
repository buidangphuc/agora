package engagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/textcheck"
)

var (
	ErrEmptyQuestionText = errors.New("question_text is required")
	ErrEmptyAnswerText   = errors.New("answer_text is required")
	ErrEmptyQuestionID   = errors.New("question_id is required")
	ErrEmptyUserID       = errors.New("user_id is required")
	ErrQuestionTooLong   = errors.New("question_text must be at most 1000 characters")
	ErrAnswerTooLong     = errors.New("answer_text must be at most 1000 characters")
	ErrQATextRefused     = errors.New("text holds contact details or a banned word")
)

type QAService struct {
	repo   store.QARepository
	logger *slog.Logger
}

func NewQAService(repo store.QARepository, logger *slog.Logger) *QAService {
	if logger == nil {
		logger = slog.Default()
	}
	return &QAService{repo: repo, logger: logger}
}

func (s *QAService) AskQuestion(
	ctx context.Context,
	listingID, userID, questionText string,
) (store.ProductQuestion, error) {
	listingID = strings.TrimSpace(listingID)
	if listingID == "" {
		return store.ProductQuestion{}, ErrEmptyListing
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return store.ProductQuestion{}, ErrEmptyUserID
	}
	questionText = strings.TrimSpace(questionText)
	if questionText == "" {
		return store.ProductQuestion{}, ErrEmptyQuestionText
	}
	if utf8.RuneCountInString(questionText) > MaxQuestionRunes {
		return store.ProductQuestion{}, ErrQuestionTooLong
	}
	if textcheck.Refused(questionText) {
		return store.ProductQuestion{}, ErrQATextRefused
	}

	q := store.ProductQuestion{
		ListingID:    listingID,
		UserID:       userID,
		QuestionText: questionText,
	}

	saved, err := s.repo.CreateQuestion(ctx, q)
	if err != nil {
		return store.ProductQuestion{}, fmt.Errorf("create question: %w", err)
	}
	return saved, nil
}

func (s *QAService) AnswerQuestion(
	ctx context.Context,
	questionID, userID, answerText string,
	isShopReply bool,
) (store.ProductAnswer, error) {
	questionID = strings.TrimSpace(questionID)
	if questionID == "" {
		return store.ProductAnswer{}, ErrEmptyQuestionID
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return store.ProductAnswer{}, ErrEmptyUserID
	}
	answerText = strings.TrimSpace(answerText)
	if answerText == "" {
		return store.ProductAnswer{}, ErrEmptyAnswerText
	}
	if utf8.RuneCountInString(answerText) > MaxAnswerRunes {
		return store.ProductAnswer{}, ErrAnswerTooLong
	}
	if textcheck.Refused(answerText) {
		return store.ProductAnswer{}, ErrQATextRefused
	}

	a := store.ProductAnswer{
		QuestionID:  questionID,
		UserID:      userID,
		AnswerText:  answerText,
		IsShopReply: isShopReply,
	}

	saved, err := s.repo.CreateAnswer(ctx, a)
	if err != nil {
		return store.ProductAnswer{}, fmt.Errorf("create answer: %w", err)
	}
	return saved, nil
}

// GetQuestion returns one question (ErrQuestionNotFound when absent).
func (s *QAService) GetQuestion(ctx context.Context, id string) (store.ProductQuestion, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return store.ProductQuestion{}, ErrEmptyQuestionID
	}
	return s.repo.GetQuestionByID(ctx, id)
}

func (s *QAService) ListQuestionsByListing(
	ctx context.Context,
	listingID string,
	offset, pageSize int,
) ([]store.ProductQuestion, int64, error) {
	listingID = strings.TrimSpace(listingID)
	if listingID == "" {
		return nil, 0, ErrEmptyListing
	}
	if offset < 0 {
		offset = 0
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	return s.repo.ListQuestionsByListing(ctx, listingID, offset, pageSize)
}
