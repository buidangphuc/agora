DROP TABLE notification_erased_users;
DROP INDEX idx_notifications_actor_id;
ALTER TABLE notifications DROP COLUMN actor_id;
