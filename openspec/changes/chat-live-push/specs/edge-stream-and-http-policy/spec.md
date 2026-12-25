## ADDED Requirements

### Requirement: A stored chat message reaches the open live room of its thread as a hint

For each `platform.chat.v1.ChatMessage` event on `CHAT_EVENTS_TOPIC`, every `gateway` replica SHALL send one `chat.message`
event to its own open connections of the room `chat:<thread id>`. The data of the event SHALL hold `message_id` and nothing
else: no text, no sender and no recipient. Other event types SHALL be ignored. A record that cannot be decoded, or that has no
thread id or message id, SHALL be skipped and counted, SHALL be logged with its partition and offset only, and SHALL NOT stop
the feed.

#### Scenario: A participant with an open room gets the hint
- **WHEN** a participant holds the live room of a thread open and a message event of that thread is published
- **THEN** the connection receives one `chat.message` event whose data is exactly the message id
- **VERIFIED BY**: `edge/gateway/internal/app/chat_feed_test.go` `TestChatEventReachesTheOpenRoom`

#### Scenario: The hint holds the message id only
- **WHEN** the event that `chat` publishes for a message is applied
- **THEN** the room of its thread gets the data `{"message_id": "<id>"}` and no other key
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestHintHoldsOnlyTheMessageID`

#### Scenario: Every replica delivers the message
- **WHEN** two gateway replicas read the same topic and one message event is published
- **THEN** the rooms of both replicas get the hint
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestEveryReplicaDeliversTheMessage`

#### Scenario: A bad record is skipped and counted
- **WHEN** an undecodable record with a user id as its key is published, and then a message event
- **THEN** the message event is delivered, one record is counted as skipped, and one warn line holds the partition and the offset but not the key
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestUndecodableRecordIsSkippedAndCounted`

#### Scenario: An event without ids is not broadcast
- **WHEN** an event of another type, a message without a thread id and a message without an id are applied
- **THEN** no room gets an event, and only the two messages are refused as bad records
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestOtherTypesAndMissingIDsAreNotBroadcast`
