DROP INDEX idx_notifications_user_audience;
DROP INDEX idx_notifications_user_id;
CREATE INDEX idx_notifications_user_id ON notifications (user_id, created_at DESC);
ALTER TABLE notifications DROP COLUMN audience;
