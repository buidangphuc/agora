UPDATE chat_messages SET message_type = 0 WHERE message_type NOT IN (0, 1, 2);
UPDATE chat_messages SET content = left(content, 4000) WHERE char_length(content) > 4000;

ALTER TABLE chat_messages
    ADD CONSTRAINT chat_messages_type_check CHECK (message_type IN (0, 1, 2)),
    ADD CONSTRAINT chat_messages_content_check CHECK (char_length(content) <= 4000);
