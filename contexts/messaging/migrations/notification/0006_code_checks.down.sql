ALTER TABLE alert_subscriptions DROP CONSTRAINT alert_subscriptions_type_check;
ALTER TABLE notifications
    DROP CONSTRAINT notifications_code_check,
    DROP CONSTRAINT notifications_type_check;
