package events

import (
	"context"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const (
	chatMessageType  = "platform.chat.v1.ChatMessage"
	chatBodyMaxRunes = 120
)

func NewChatHandler(pool TxBeginner, names SenderNames, logger *slog.Logger) consume.Handler {
	logger = orDefault(logger)
	return func(ctx context.Context, r consume.Record) error {
		env, err := decode(r.Value)
		if err != nil {
			return err
		}
		if env.GetType() != chatMessageType {
			return nil
		}
		return apply(ctx, pool, chatConsumerName, env.GetEventId(), func(tx pgx.Tx) error {
			var m chatv1.ChatMessage
			if err := unmarshal(env.GetPayload(), &m); err != nil {
				return err
			}
			if m.GetThreadId() == "" {
				return consume.Permanent(errMissing("ChatMessage thread_id"))
			}
			recipient := m.GetRecipientId()
			if recipient == "" {
				logger.WarnContext(ctx, "chat event without recipient_id; skipping", "thread_id", m.GetThreadId())
				return nil
			}
			if recipient == m.GetSenderId() {
				return nil
			}
			audience := notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
			if recipient == m.GetSellerId() {
				audience = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER
			}
			n := &notificationv1.Notification{
				UserId:   recipient,
				Audience: audience,
				Code:     notificationv1.NotificationCode_NOTIFICATION_CODE_CHAT_MESSAGE_RECIPIENT,
				Params:   &notificationv1.NotificationParams{SenderErased: proto.Bool(true)},
				Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_CHAT,
				LinkUrl:  "/chat/" + m.GetThreadId(),
			}
			erased, err := store.LockSenderAndCheckErased(ctx, tx, m.GetSenderId())
			if err != nil {
				return err
			}
			if erased {
				return notifyRespectingPrefs(ctx, tx, logger, n)
			}
			n.Params = &notificationv1.NotificationParams{MessageExcerpt: proto.String(truncateRunes(m.GetContent(), chatBodyMaxRunes))}
			if names != nil {
				if name := strings.TrimSpace(names.ResolveSenderName(ctx, m.GetSenderId(), m.GetSellerId())); name != "" {
					n.Params.SenderName = &name
				}
			}
			return notifyFromRespectingPrefs(ctx, tx, logger, n, m.GetSenderId())
		})
	}
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit])
}
