package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"

	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/chat"
	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/store"
	"github.com/buidangphuc/agora/contexts/messaging/chat/internal/upstream"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
)

const (
	threadsDefaultPageSize  = 20
	messagesDefaultPageSize = 50
	maxPageSize             = 100

	refusalDomain = "chat"
)

type NameReader interface {
	DisplayName(ctx context.Context, userID string) string
}

type Handler struct {
	chatv1.UnimplementedChatServiceServer
	svc    *chat.Service
	names  NameReader
	logger *slog.Logger
	errs   grpcx.ErrorTable
}

func NewHandler(svc *chat.Service, names NameReader, logger *slog.Logger) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("rpc: service is required")
	}
	if names == nil {
		return nil, errors.New("rpc: name reader is required")
	}
	if logger == nil {
		return nil, errors.New("rpc: logger is required")
	}
	errs, err := grpcx.NewErrorTable(
		grpcx.Rule{Target: chat.ErrSelfChat, Code: codes.InvalidArgument, Reason: "CHAT_OWN_SHOP", Domain: refusalDomain},
		grpcx.Rule{Target: chat.ErrEmptySender, Code: codes.InvalidArgument},
		grpcx.Rule{Target: chat.ErrEmptyContent, Code: codes.InvalidArgument, Reason: "CHAT_MESSAGE_EMPTY", Domain: refusalDomain},
		grpcx.Rule{Target: chat.ErrEmptyThreadID, Code: codes.InvalidArgument},
		grpcx.Rule{Target: chat.ErrEmptyListing, Code: codes.InvalidArgument},
		grpcx.Rule{
			Target: chat.ErrNotListingOwner, Code: codes.InvalidArgument, Message: "seller is not the owner of the listing",
			Reason: "CHAT_SELLER_NOT_OF_LISTING", Domain: refusalDomain,
		},
		grpcx.Rule{
			Target: chat.ErrContentTooLong, Code: codes.InvalidArgument, Message: "content too long",
			Reason: "CHAT_MESSAGE_LENGTH", Domain: refusalDomain, Metadata: map[string]string{"max": strconv.Itoa(chat.MaxContentRunes)},
		},
		grpcx.Rule{Target: chat.ErrMessageType, Code: codes.InvalidArgument},
		grpcx.Rule{Target: chat.ErrPayload, Code: codes.InvalidArgument, Reason: "CHAT_PAYLOAD_REFUSED", Domain: refusalDomain},
		grpcx.Rule{Target: upstream.ErrListingNotFound, Code: codes.NotFound, Message: "listing not found"},
		grpcx.Rule{Target: upstream.ErrDomainUnavailable, Code: codes.Unavailable, Message: "listing service unavailable"},
		grpcx.Rule{Target: chat.ErrUnauthorizedChat, Code: codes.PermissionDenied, Message: "unauthorized to access this thread"},
		grpcx.Rule{Target: store.ErrThreadNotFound, Code: codes.NotFound, Message: "thread not found"},
	)
	if err != nil {
		return nil, err
	}
	return &Handler{svc: svc, names: names, logger: logger, errs: errs}, nil
}

func Register(srv *grpc.Server, h *Handler) {
	chatv1.RegisterChatServiceServer(srv, h)
}

func (h *Handler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}

func pageParams(p *commonv1.PageRequest, def int) (page, size int) {
	page, size = 1, def
	if n := int(p.GetPageSize()); n > 0 && n <= maxPageSize {
		size = n
	}
	if n, err := strconv.Atoi(p.GetCursor()); err == nil && n > 0 {
		page = n
	}
	return page, size
}

func pageResponse(page, size int, total int64) *commonv1.PageResponse {
	var next string
	if int64(page*size) < total {
		next = strconv.Itoa(page + 1)
	}
	return &commonv1.PageResponse{Total: total, NextCursor: next}
}

func (h *Handler) GetOrCreateThread(ctx context.Context, req *chatv1.GetOrCreateThreadRequest) (*chatv1.GetOrCreateThreadResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetSellerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	if p.ID == req.GetSellerId() {
		return nil, h.fail(ctx, chat.ErrSelfChat)
	}
	thread, err := h.svc.GetOrCreateThread(ctx, p.ID, req.GetSellerId(), req.GetListingId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &chatv1.GetOrCreateThreadResponse{Thread: toWireThread(thread)}, nil
}

func (h *Handler) ListThreads(ctx context.Context, req *chatv1.ListThreadsRequest) (*chatv1.ListThreadsResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	page, size := pageParams(req.GetPage(), threadsDefaultPageSize)
	threads, total, err := h.svc.ListThreads(ctx, p.ID, page, size)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*chatv1.ChatThread, 0, len(threads))
	for _, t := range threads {
		out = append(out, toWireThread(t))
	}
	return &chatv1.ListThreadsResponse{Threads: out, Page: pageResponse(page, size, total)}, nil
}

func (h *Handler) GetThreadMessages(ctx context.Context, req *chatv1.GetThreadMessagesRequest) (*chatv1.GetThreadMessagesResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetThreadId() == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id is required")
	}
	page, size := pageParams(req.GetPage(), messagesDefaultPageSize)
	msgs, total, err := h.svc.GetThreadMessages(ctx, req.GetThreadId(), p.ID, page, size)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &chatv1.GetThreadMessagesResponse{Messages: toWireMessages(msgs), Page: pageResponse(page, size, total)}, nil
}

func (h *Handler) SearchMessages(ctx context.Context, req *chatv1.SearchMessagesRequest) (*chatv1.SearchMessagesResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	page, size := pageParams(req.GetPage(), messagesDefaultPageSize)
	msgs, total, err := h.svc.SearchMessages(ctx, p.ID, req.GetQuery(), page, size)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &chatv1.SearchMessagesResponse{Messages: toWireMessages(msgs), Page: pageResponse(page, size, total)}, nil
}

func (h *Handler) SendMessage(ctx context.Context, req *chatv1.SendMessageRequest) (*chatv1.SendMessageResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetThreadId() == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id is required")
	}
	if req.GetContent() == "" {
		return nil, h.fail(ctx, chat.ErrEmptyContent)
	}
	senderName := h.names.DisplayName(ctx, p.ID)
	msg, err := h.svc.SendRichMessage(ctx, req.GetThreadId(), p.ID, senderName, req.GetContent(), req.GetMessageType(), req.GetListingId(), req.GetPayload())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &chatv1.SendMessageResponse{Message: toWireMessage(msg)}, nil
}

func (h *Handler) MarkThreadRead(ctx context.Context, req *chatv1.MarkThreadReadRequest) (*chatv1.MarkThreadReadResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetThreadId() == "" {
		return nil, status.Error(codes.InvalidArgument, "thread_id is required")
	}
	if err := h.svc.MarkThreadRead(ctx, req.GetThreadId(), p.ID); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &chatv1.MarkThreadReadResponse{}, nil
}

func (h *Handler) ListQuickReplies(ctx context.Context, _ *chatv1.ListQuickRepliesRequest) (*chatv1.ListQuickRepliesResponse, error) {
	if _, err := auth.RequirePrincipal(ctx); err != nil {
		return nil, err
	}
	return &chatv1.ListQuickRepliesResponse{Replies: h.svc.QuickReplies()}, nil
}

func toWireMessages(msgs []store.ChatMessage) []*chatv1.ChatMessage {
	out := make([]*chatv1.ChatMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, toWireMessage(m))
	}
	return out
}

func toWireThread(t store.ChatThread) *chatv1.ChatThread {
	var last *timestamppb.Timestamp
	if t.LastMessageAt != nil {
		last = timestamppb.New(*t.LastMessageAt)
	}
	return &chatv1.ChatThread{
		Id:                t.ID,
		BuyerId:           t.BuyerID,
		SellerId:          t.SellerID,
		ListingId:         t.ListingID,
		ListingTitle:      t.ListingTitle,
		ListingImageUrl:   t.ListingImageURL,
		LastMessageText:   t.LastMessageText,
		LastMessageErased: t.LastMessageErased,
		LastMessageAt:     last,
		UnreadCountBuyer:  t.UnreadCountBuyer,
		UnreadCountSeller: t.UnreadCountSeller,
		CreatedAt:         timestamppb.New(t.CreatedAt),
		UpdatedAt:         timestamppb.New(t.UpdatedAt),
	}
}

func toWireMessage(m store.ChatMessage) *chatv1.ChatMessage {
	return &chatv1.ChatMessage{
		Id:          m.ID,
		ThreadId:    m.ThreadID,
		SenderId:    m.SenderID,
		SenderName:  m.SenderName,
		Content:     m.Content,
		CreatedAt:   timestamppb.New(m.CreatedAt),
		MessageType: m.MessageType,
		ListingId:   m.ListingID,
		Payload:     m.Payload,
		Erased:      m.Erased,
	}
}
