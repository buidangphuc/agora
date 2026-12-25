## ADDED Requirements

### Requirement: The chat feed always runs and never decides readiness

`app.Run` SHALL start the chat feed in every `ENV`. It SHALL read `CHAT_EVENTS_TOPIC` (default `chat.events`) without a
consumer group, so that every replica reads every partition, and SHALL start at the end of the topic. It SHALL NOT register a
health check: a gateway that cannot read the topic starts, stays as ready as it is without the feed, and keeps its rooms open.
It SHALL report `gateway_chat_feed_up`, `gateway_chat_feed_lag` and `gateway_chat_feed_skipped`.

#### Scenario: Old messages are not replayed at start
- **WHEN** a message event is on the topic before the feed starts, and further ones are published after it
- **THEN** the later ones are delivered and the old one never is
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestOldMessagesAreNotReplayedAtStart`

#### Scenario: The feed creates no consumer group
- **WHEN** the feed has delivered a message from a real broker
- **THEN** the broker lists no consumer group
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestFeedCreatesNoConsumerGroup`

#### Scenario: A broker outage keeps readiness and the rooms
- **WHEN** a gateway is ready and the broker then stops
- **THEN** the gateway stays ready, and a participant can still open the live room of a thread
- **VERIFIED BY**: `edge/gateway/internal/app/chat_feed_test.go` `TestBrokerOutageKeepsReadinessAndRooms`

#### Scenario: The gauges follow the broker
- **WHEN** the feed runs against a reachable broker that then stops
- **THEN** `gateway_chat_feed_up` reads 1 and, within 15 s of the stop, 0
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestGaugesFollowTheBroker`

#### Scenario: The topic is a setting
- **WHEN** config loads without `CHAT_EVENTS_TOPIC`, then with `CHAT_EVENTS_TOPIC=chat.custom`
- **THEN** the topic is `chat.events`, then `chat.custom`
- **VERIFIED BY**: `edge/gateway/internal/config/config_test.go` `TestChatEventsTopic`
