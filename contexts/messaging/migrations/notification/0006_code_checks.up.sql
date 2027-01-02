DELETE FROM notifications WHERE type NOT IN (0, 1, 2, 3, 4, 5, 6, 7) OR code NOT IN (0, 1, 2, 3, 4, 7, 9, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 115, 116, 117, 118, 120, 121, 130, 131, 132, 133, 134, 135, 136, 137, 150, 151, 152, 153, 154, 155, 156, 157, 158, 160, 161, 162, 163);
DELETE FROM alert_subscriptions WHERE type NOT IN (1, 2);

ALTER TABLE notifications
    ADD CONSTRAINT notifications_type_check CHECK (type IN (0, 1, 2, 3, 4, 5, 6, 7)),
    ADD CONSTRAINT notifications_code_check CHECK (code IN (0, 1, 2, 3, 4, 7, 9, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 115, 116, 117, 118, 120, 121, 130, 131, 132, 133, 134, 135, 136, 137, 150, 151, 152, 153, 154, 155, 156, 157, 158, 160, 161, 162, 163));
ALTER TABLE alert_subscriptions
    ADD CONSTRAINT alert_subscriptions_type_check CHECK (type IN (1, 2));
