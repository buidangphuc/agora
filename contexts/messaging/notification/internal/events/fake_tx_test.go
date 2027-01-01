package events_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type scriptedPool struct {
	tx       *scriptedTx
	beginErr error
	begins   int
}

func (p *scriptedPool) Begin(context.Context) (pgx.Tx, error) {
	p.begins++
	if p.beginErr != nil {
		return nil, p.beginErr
	}
	return p.tx, nil
}

type scriptedTx struct {
	pgx.Tx
	price       *int64
	stock       *int32
	subscribers map[notificationv1.AlertType][]string
	duplicate   bool
	dedupeErr   error
	commitErr   error
	prefs       []byte
	prefsErr    error
	onInsert    func()

	statements   []string
	created      []*notificationv1.Notification
	commits      int
	rollbacks    int
	rollbackErrs []error
}

func (s *scriptedTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	sql = strings.Join(strings.Fields(sql), " ")
	s.statements = append(s.statements, sql)
	switch {
	case strings.HasPrefix(sql, "INSERT INTO processed_events "):
		if s.dedupeErr != nil {
			return pgconn.CommandTag{}, s.dedupeErr
		}
		if s.duplicate {
			return pgconn.NewCommandTag("INSERT 0 0"), nil
		}
	case strings.HasPrefix(sql, "INSERT INTO notifications "):
		params := &notificationv1.NotificationParams{}
		if err := protojson.Unmarshal(args[10].([]byte), params); err != nil {
			return pgconn.CommandTag{}, err
		}
		code := notificationv1.NotificationCode(args[9].(int))
		if code == notificationv1.NotificationCode_NOTIFICATION_CODE_UNSPECIFIED && proto.Size(params) == 0 {
			params = nil
		}
		s.created = append(s.created, &notificationv1.Notification{
			Code:    code,
			Params:  params,
			UserId:  args[1].(string),
			Title:   args[2].(string),
			Body:    args[3].(string),
			Type:    notificationv1.NotificationType(args[4].(int)),
			LinkUrl: args[5].(string),

			Audience: notificationv1.NotificationAudience(args[11].(int)),
		})
		if s.onInsert != nil {
			s.onInsert()
		}
	case strings.HasPrefix(sql, "SELECT pg_advisory_xact_lock"),
		strings.HasPrefix(sql, "INSERT INTO listing_last_seen "),
		strings.HasPrefix(sql, "INSERT INTO listing_low_stock_state "),
		strings.HasPrefix(sql, "DELETE FROM listing_low_stock_state "),
		strings.HasPrefix(sql, "DELETE FROM listing_decision_seen "):
	default:
		return pgconn.CommandTag{}, fmt.Errorf("unscripted statement %q", sql)
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (s *scriptedTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	sql = strings.Join(strings.Fields(sql), " ")
	s.statements = append(s.statements, sql)
	return scriptedRow(func(dest ...any) error {
		switch {
		case strings.HasPrefix(sql, "SELECT EXISTS (SELECT 1 FROM notification_erased_users "):
			*dest[0].(*bool) = false
		case strings.HasPrefix(sql, "SELECT prefs FROM notification_prefs "):
			if s.prefsErr != nil {
				return s.prefsErr
			}
			if s.prefs == nil {
				return pgx.ErrNoRows
			}
			*dest[0].(*[]byte) = s.prefs
		case strings.HasPrefix(sql, "SELECT price FROM listing_last_seen "):
			*dest[0].(**int64) = s.price
		case strings.HasPrefix(sql, "SELECT stock FROM listing_last_seen "):
			*dest[0].(**int32) = s.stock
		default:
			return fmt.Errorf("unscripted query %q", sql)
		}
		return nil
	})
}

func (s *scriptedTx) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	sql = strings.Join(strings.Fields(sql), " ")
	s.statements = append(s.statements, sql)
	if !strings.Contains(sql, "FROM alert_subscriptions WHERE listing_id = $1 AND type = $2") {
		return nil, fmt.Errorf("unscripted query %q", sql)
	}
	kind := notificationv1.AlertType(args[1].(int))
	return &subscriptionRows{listing: args[0].(string), kind: kind, users: s.subscribers[kind]}, nil
}

func (s *scriptedTx) Commit(context.Context) error {
	s.commits++
	return s.commitErr
}

func (s *scriptedTx) Rollback(ctx context.Context) error {
	s.rollbacks++
	if ctx.Err() != nil {
		s.rollbackErrs = append(s.rollbackErrs, ctx.Err())
	}
	return nil
}

func (s *scriptedTx) ran(prefix string) bool {
	for _, sql := range s.statements {
		if strings.HasPrefix(sql, prefix) {
			return true
		}
	}
	return false
}

type scriptedRow func(dest ...any) error

func (r scriptedRow) Scan(dest ...any) error { return r(dest...) }

type subscriptionRows struct {
	pgx.Rows
	listing string
	kind    notificationv1.AlertType
	users   []string
	next    int
}

func (r *subscriptionRows) Next() bool {
	r.next++
	return r.next <= len(r.users)
}

func (r *subscriptionRows) Scan(dest ...any) error {
	user := r.users[r.next-1]
	*dest[0].(*string) = "alert_" + user
	*dest[1].(*string) = user
	*dest[2].(*string) = r.listing
	*dest[3].(*int32) = int32(r.kind)
	return nil
}

func (r *subscriptionRows) Err() error { return nil }
func (r *subscriptionRows) Close()     {}
