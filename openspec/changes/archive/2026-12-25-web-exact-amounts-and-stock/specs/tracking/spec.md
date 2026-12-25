## MODIFIED Requirements

### Requirement: Batched beacon queue and item fan-out
The frontend SHALL fan a multi-item event out into one beacon per item sharing one `event_group_id`, and SHALL send queued beacons as one array in a single POST to `/api/track`, flushing at 20 events, 2 s idle, or `visibilitychange: hidden`. When the queued beacons exceed 100 events or 64 KiB of UTF-8, the frontend SHALL send them in order in several requests that each stay inside both limits, and SHALL send every beacon once.

#### Scenario: One request per rendered list
- **WHEN** a grid of 12 items renders and 2 s elapse
- **THEN** the browser sends exactly 1 `POST /api/track` whose body is an array of 12 beacons
- **VERIFIED BY**: `apps/buyer/src/features/tracking/listImpressions.test.tsx` `[One request per rendered list] a grid of 12 sends exactly 1 POST /api/track with 12 beacons`

#### Scenario: Size flush boundary
- **WHEN** the 20th beacon is enqueued
- **THEN** the queue flushes immediately in one request carrying 20 beacons
- **VERIFIED BY**: `packages/web/analytics/src/fanout.test.ts` "[Size flush boundary] 19 beacons stay queued; the 20th flushes immediately as one request of 20"

#### Scenario: Page hidden flushes pending beacons
- **WHEN** `visibilitychange` fires with state hidden while 3 beacons are queued
- **THEN** the queue sends those 3 beacons before the page is suspended
- **VERIFIED BY**: `packages/web/analytics/src/fanout.test.ts` "[Page hidden flushes pending beacons] visibilitychange hidden with 3 queued sends all 3 before any timer"

#### Scenario: Fan-out rows share a group id
- **WHEN** a `view_item_list` of N=5 items is dispatched
- **THEN** 5 beacons are produced, each with a distinct `event_id`, the same non-empty `event_group_id`, and its own `position`, `price`, `item_list_id`
- **VERIFIED BY**: `apps/buyer/src/features/tracking/listImpressions.test.tsx` `[Fan-out rows share a group id] the 12 beacons share one non-empty eventGroupId and have distinct eventIds, positions and item_list_id home_feed`

#### Scenario: A large buffer leaves in requests the collector accepts
- **WHEN** 19 beacons wait and a list of 182 more is enqueued
- **THEN** the queue sends requests of 100, 100 and 1 beacons in the order of the queue, and each beacon once
- **VERIFIED BY**: `packages/web/analytics/src/queue.limits.test.ts` "a buffer of %i events leaves in requests of %j"

#### Scenario: Long texts never push a request over 64 KiB
- **WHEN** 119 beacons with paths of 512 characters are flushed, in ASCII and in Vietnamese
- **THEN** no request body is over 65536 bytes and each beacon is sent once
- **VERIFIED BY**: `packages/web/analytics/src/queue.limits.test.ts` "%s never push a request over 64 KiB"; `packages/web/analytics/src/queue.limits.test.ts` "a request of exactly 64 KiB stays whole and one more byte splits it"
