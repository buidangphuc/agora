package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type Notifications struct{ q Querier }

func NewNotifications(q Querier) *Notifications { return &Notifications{q: q} }

func (r *Notifications) CreateNotification(ctx context.Context, n *notificationv1.Notification) (*notificationv1.Notification, error) {
	return r.CreateNotificationFrom(ctx, n, "")
}

func (r *Notifications) CreateNotificationFrom(ctx context.Context, n *notificationv1.Notification, actorID string) (*notificationv1.Notification, error) {
	if n.Id == "" {
		n.Id = "noti_" + uuid.NewString()
	}
	params, err := marshalParams(n.Params)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	_, err = r.q.Exec(ctx, `
		INSERT INTO notifications (id, user_id, title, body, type, link_url, is_read, created_at, actor_id, code, params, audience)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12)
	`, n.Id, n.UserId, n.Title, n.Body, int(n.Type), n.LinkUrl, n.IsRead, now, actorID, int(n.Code), params, int(n.Audience))
	if err != nil {
		return nil, err
	}
	n.CreatedAt = timestamppb.New(now)
	return n, nil
}

const noticeColumns = `SELECT id, user_id, title, body, type, link_url, is_read, created_at, code, params, audience FROM notifications`

const (
	listAll = noticeColumns + `
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`
	listOfAudience = noticeColumns + `
		WHERE user_id = $1 AND audience = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4`
	countAll        = `SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND is_read = false`
	countOfAudience = `SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND audience = $2 AND is_read = false`
	markAll         = `UPDATE notifications SET is_read = true WHERE user_id = $1 AND is_read = false`
	markOfAudience  = `UPDATE notifications SET is_read = true WHERE user_id = $1 AND audience = $2 AND is_read = false`
)

func scoped(all, ofAudience, userID string, audience notificationv1.NotificationAudience) (string, []any) {
	if audience == notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_UNSPECIFIED {
		return all, []any{userID}
	}
	return ofAudience, []any{userID, int(audience)}
}

func (r *Notifications) ListNotifications(ctx context.Context, userID string, audience notificationv1.NotificationAudience, limit, offset int) ([]*notificationv1.Notification, int32, error) {
	sql, args := scoped(listAll, listOfAudience, userID, audience)
	rows, err := r.q.Query(ctx, sql, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var notis []*notificationv1.Notification
	for rows.Next() {
		var n notificationv1.Notification
		var t, code, to int32
		var params []byte
		var createdAt time.Time
		if err := rows.Scan(&n.Id, &n.UserId, &n.Title, &n.Body, &t, &n.LinkUrl, &n.IsRead, &createdAt, &code, &params, &to); err != nil {
			return nil, 0, err
		}
		n.Type = notificationv1.NotificationType(t)
		n.Audience = notificationv1.NotificationAudience(to)
		n.CreatedAt = timestamppb.New(createdAt)
		n.Code = notificationv1.NotificationCode(code)
		if n.Params, err = unmarshalParams(n.Code, params); err != nil {
			return nil, 0, err
		}
		notis = append(notis, &n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()

	total, err := r.GetUnreadCount(ctx, userID, audience)
	if err != nil {
		return nil, 0, err
	}
	return notis, total, nil
}

func (r *Notifications) MarkAsRead(ctx context.Context, id, userID string, audience notificationv1.NotificationAudience) error {
	if id == "" {
		sql, args := scoped(markAll, markOfAudience, userID, audience)
		_, err := r.q.Exec(ctx, sql, args...)
		return err
	}
	tag, err := r.q.Exec(ctx, "UPDATE notifications SET is_read = true WHERE id = $1 AND user_id = $2", id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Notifications) GetUnreadCount(ctx context.Context, userID string, audience notificationv1.NotificationAudience) (int32, error) {
	sql, args := scoped(countAll, countOfAudience, userID, audience)
	var count int32
	err := r.q.QueryRow(ctx, sql, args...).Scan(&count)
	return count, err
}
