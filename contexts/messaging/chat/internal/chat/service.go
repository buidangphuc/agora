package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/store"
	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/upstream"
)

const (
	maxContentRunes = 4000
	maxPayloadBytes = 4096
)

const (
	messageText int32 = iota
	messageListingCard
	messageQuickReply
)

var (
	ErrEmptySender      = errors.New("sender_id is required")
	ErrEmptyContent     = errors.New("message content cannot be empty")
	ErrEmptyThreadID    = errors.New("thread_id is required")
	ErrUnauthorizedChat = errors.New("user is not a participant in this chat thread")
	ErrSelfChat         = errors.New("cannot create chat thread with oneself")
	ErrEmptyListing     = errors.New("listing_id is required")
	ErrNotListingOwner  = errors.New("seller is not the owner of the listing")
	ErrContentTooLong   = errors.New("content too long")
	ErrMessageType      = errors.New("unsupported message type")
	ErrPayload          = errors.New("payload must be valid JSON of at most 4096 bytes")
)

type Service struct {
	repo     store.ChatRepository
	listings upstream.ListingReader
	logger   *slog.Logger
}

func NewService(repo store.ChatRepository, listings upstream.ListingReader, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{repo: repo, listings: listings, logger: logger}
}

func (s *Service) GetOrCreateThread(
	ctx context.Context,
	buyerID, sellerID, listingID string,
) (store.ChatThread, error) {
	if buyerID == "" || sellerID == "" {
		return store.ChatThread{}, errors.New("buyer_id and seller_id are required")
	}
	if listingID == "" {
		return store.ChatThread{}, ErrEmptyListing
	}
	if buyerID == sellerID {
		return store.ChatThread{}, ErrSelfChat
	}
	listing, err := s.listings.ReadListing(ctx, listingID)
	if err != nil {
		return store.ChatThread{}, err
	}
	if listing.SellerID != sellerID {
		return store.ChatThread{}, ErrNotListingOwner
	}
	return s.repo.GetOrCreateThread(ctx, buyerID, sellerID, listingID, listing.Title, listing.ImageKey)
}

func (s *Service) ListThreads(
	ctx context.Context,
	userID string,
	page, pageSize int,
) ([]store.ChatThread, int64, error) {
	if userID == "" {
		return nil, 0, ErrEmptySender
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	return s.repo.ListThreadsForUser(ctx, userID, offset, pageSize)
}

func (s *Service) GetThreadMessages(
	ctx context.Context,
	threadID, userID string,
	page, pageSize int,
) ([]store.ChatMessage, int64, error) {
	if threadID == "" {
		return nil, 0, ErrEmptyThreadID
	}
	thread, err := s.repo.GetThreadByID(ctx, threadID)
	if err != nil {
		return nil, 0, err
	}
	if thread.BuyerID != userID && thread.SellerID != userID {
		return nil, 0, ErrUnauthorizedChat
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	return s.repo.GetThreadMessages(ctx, threadID, offset, pageSize)
}

// SearchMessages returns the caller's messages whose content matches query,
// scoped to threads where the caller participates. A blank query returns an
// empty result (no full-table scan).
func (s *Service) SearchMessages(
	ctx context.Context,
	userID, query string,
	page, pageSize int,
) ([]store.ChatMessage, int64, error) {
	if userID == "" {
		return nil, 0, ErrEmptySender
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return []store.ChatMessage{}, 0, nil
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	return s.repo.SearchMessages(ctx, userID, query, offset, pageSize)
}

// SendMessage sends a plain TEXT message. Kept for back-compat; delegates to
// SendRichMessage with MessageType TEXT and no rich payload.
func (s *Service) SendMessage(
	ctx context.Context,
	threadID, senderID, senderName, content string,
) (store.ChatMessage, error) {
	return s.SendRichMessage(ctx, threadID, senderID, senderName, content, 0, "", "")
}

// SendRichMessage persists a message that may carry a rich type (LISTING_CARD /
// QUICK_REPLY) plus an optional listing_id and JSON payload. Auth-scoped: only a
// thread participant may send. A listing card names its listing, and a payload of
// any type is JSON of bounded size.
func (s *Service) SendRichMessage(
	ctx context.Context,
	threadID, senderID, senderName, content string,
	messageType int32, listingID, payload string,
) (store.ChatMessage, error) {
	if threadID == "" {
		return store.ChatMessage{}, ErrEmptyThreadID
	}
	if senderID == "" {
		return store.ChatMessage{}, ErrEmptySender
	}
	if content == "" {
		return store.ChatMessage{}, ErrEmptyContent
	}

	thread, err := s.repo.GetThreadByID(ctx, threadID)
	if err != nil {
		return store.ChatMessage{}, err
	}
	if thread.BuyerID != senderID && thread.SellerID != senderID {
		return store.ChatMessage{}, ErrUnauthorizedChat
	}
	if utf8.RuneCountInString(content) > maxContentRunes {
		return store.ChatMessage{}, ErrContentTooLong
	}
	if err := checkRich(messageType, listingID, payload); err != nil {
		return store.ChatMessage{}, err
	}

	msg := store.ChatMessage{
		ThreadID:    threadID,
		SenderID:    senderID,
		SenderName:  senderName,
		Content:     content,
		MessageType: messageType,
		ListingID:   listingID,
		Payload:     payload,
		// The event (not the RPC response) carries the recipient, the thread
		// participant who did not send it, so consumers need no call back here.
		RecipientID: recipientOf(thread, senderID),
		SellerID:    thread.SellerID,
	}

	saved, err := s.repo.SaveMessage(ctx, msg)
	if err != nil {
		return store.ChatMessage{}, fmt.Errorf("save message: %w", err)
	}
	return saved, nil
}

func checkRich(messageType int32, listingID, payload string) error {
	switch messageType {
	case messageText, messageQuickReply:
	case messageListingCard:
		if listingID == "" {
			return ErrEmptyListing
		}
	default:
		return ErrMessageType
	}
	if payload != "" && (len(payload) > maxPayloadBytes || !json.Valid([]byte(payload))) {
		return ErrPayload
	}
	return nil
}

// QuickReplies returns the built-in Vietnamese replies, the same for every seller.
func (s *Service) QuickReplies() []string {
	return []string{
		"Chào bạn, sản phẩm vẫn còn hàng nhé!",
		"Bạn muốn xem thêm hình ảnh không ạ?",
		"Shop hỗ trợ xem nhà/sản phẩm trực tiếp.",
		"Bạn để lại số điện thoại, shop sẽ liên hệ ngay.",
	}
}

func (s *Service) GetThread(ctx context.Context, threadID, userID string) (store.ChatThread, error) {
	if threadID == "" {
		return store.ChatThread{}, ErrEmptyThreadID
	}
	if userID == "" {
		return store.ChatThread{}, ErrEmptySender
	}
	thread, err := s.repo.GetThreadByID(ctx, threadID)
	if err != nil {
		return store.ChatThread{}, err
	}
	if thread.BuyerID != userID && thread.SellerID != userID {
		return store.ChatThread{}, ErrUnauthorizedChat
	}
	return thread, nil
}

func (s *Service) MarkThreadRead(ctx context.Context, threadID, userID string) error {
	if threadID == "" {
		return ErrEmptyThreadID
	}
	if userID == "" {
		return ErrEmptySender
	}
	thread, err := s.repo.GetThreadByID(ctx, threadID)
	if err != nil {
		return err
	}
	if thread.BuyerID != userID && thread.SellerID != userID {
		return ErrUnauthorizedChat
	}
	return s.repo.MarkThreadRead(ctx, threadID, userID)
}

// recipientOf returns the thread participant who is not senderID.
func recipientOf(t store.ChatThread, senderID string) string {
	if t.BuyerID == senderID {
		return t.SellerID
	}
	return t.BuyerID
}
