ALTER TABLE notifications ADD COLUMN actor_id VARCHAR(64);
CREATE INDEX idx_notifications_actor_id ON notifications (actor_id) WHERE actor_id IS NOT NULL;

CREATE TABLE notification_erased_users (
    user_hash TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

UPDATE notifications SET title = 'Tin nhắn mới', body = 'Nội dung đã bị xoá' WHERE type = 4;
