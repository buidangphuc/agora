## ADDED Requirements

### Requirement: The live room of a chat thread is open to its two participants only

`gateway` SHALL open an `/api/events/live` room `chat:<thread id>` only for the buyer or the seller of that thread. After the
credential checks and before it subscribes, it SHALL ask the chat service once, with `GetThreadMessages` as the caller, and
SHALL discard the returned content. A refusal and an unknown thread SHALL give the same HTTP 403 answer. Any other failure
SHALL give HTTP 503 and one `edge.upstream_error` log line with the request id and the
upstream code, and without the thread id or the user id. A scope, `admin` included, SHALL NOT open a room. The check runs at open only, because the
participants of a thread never change; an open connection still ends when its token expires or its session is revoked.

#### Scenario: A stranger cannot open the live room of a thread
- **WHEN** a signed-in buyer who is not in the thread requests `/api/events/live?room=chat:<thread id>`, and the buyer and the seller of the thread request the same room
- **THEN** the stranger gets HTTP 403 and no event, and the buyer and the seller each get the `connected` event

#### Scenario: The gateway asks chat once, as the caller
- **WHEN** a participant opens the room with an `Authorization` header, and again with only the `session` cookie
- **THEN** each open makes one `GetThreadMessages` call with the thread id, page size 1, the request id and that participant as the principal, and no message content reaches the stream
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEChatRoomAsksChatOnceAsTheCaller`

#### Scenario: A refusal does not tell whether the thread exists
- **WHEN** a signed-in stranger requests the room of another pair's thread, and the room of a thread that does not exist
- **THEN** both answers are HTTP 403 with the same body
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEChatRoomRefusalDoesNotTellWhetherTheThreadExists`, `edge/gateway/internal/edge/realtime_test.go` `TestSSERoomAuthorization`

#### Scenario: The room stays closed when chat cannot answer
- **WHEN** a participant requests the room while the chat service is unavailable, does not answer in time or fails
- **THEN** the gateway answers HTTP 503 without upstream detail and the broker holds no entry for that room
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEChatRoomFailsClosedWhenChatIsDown`, `edge/gateway/internal/edge/sse_edge_test.go` `TestSSERefusedChatRoomIsNeverCreated`

#### Scenario: A failed check logs the upstream code
- **WHEN** chat answers the check with `Internal`, `Unauthenticated` or `DeadlineExceeded`, with a message that names the thread and the user
- **THEN** the gateway log has an `edge.upstream_error` line with the request id and that code, no line holds the thread id or the user id, and a refusal writes no such line
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_edge_test.go` `TestSSEChatRoomFailureLogsTheUpstreamCode`

#### Scenario: No call is made per event
- **WHEN** a participant holds an open room while 100 events are broadcast to it
- **THEN** chat has received exactly one call
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSERoomsMakeNoChatCallPerEvent`

#### Scenario: Other rooms and refused credentials never reach chat
- **WHEN** clients open a `global`, `listing:`, `user:` and `ops:` room, and an anonymous client and one with an invalid token request a chat room
- **THEN** chat receives no call, and the two chat requests are answered HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEOtherRoomsNeverAskChat`

### Requirement: A stream whose upstream goes silent is ended

While `gateway` relays `ChatService/StreamChat` it SHALL wait at most 45 seconds for each upstream message. When that time
passes it SHALL cancel the upstream call and end the stream with `deadline_exceeded`. The time spent sending to the client
SHALL NOT count, and the total length of a stream SHALL NOT be limited. The limit is a constant, not a setting.

#### Scenario: A stalled stream is ended
- **WHEN** the upstream sends one delta, or none, and then nothing for the idle limit
- **THEN** the stream ends with `deadline_exceeded` and the upstream call is cancelled
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_idle_test.go` `TestStalledStreamEndsWithDeadlineExceeded`

#### Scenario: A steady stream longer than the limit completes
- **WHEN** the upstream keeps sending deltas at intervals under the idle limit for longer than the limit in total
- **THEN** every delta is delivered and the stream ends without an error
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_idle_test.go` `TestSteadyStreamLongerThanTheIdleLimitCompletes`

#### Scenario: A slow reader is not cut
- **WHEN** each write to the client takes longer than the idle limit while the upstream answers at once
- **THEN** every delta is delivered and the upstream call is not cancelled
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_idle_test.go` `TestSlowReaderIsNotCutByTheIdleLimit`
