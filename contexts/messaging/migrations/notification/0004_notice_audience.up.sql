TRUNCATE notifications;
ALTER TABLE notifications ADD COLUMN audience INT NOT NULL CHECK (audience IN (1, 2));
DROP INDEX idx_notifications_user_id;
CREATE INDEX idx_notifications_user_id ON notifications (user_id, created_at DESC, id DESC);
CREATE INDEX idx_notifications_user_audience ON notifications (user_id, audience, created_at DESC, id DESC);
