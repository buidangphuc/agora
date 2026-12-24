## Why

- Revenue days, forecast days, cohort weeks and the check-in day are cut at midnight UTC, which is 07:00 in Vietnam. A sale at 06:00 stands under the day before, and the seller sees wrong day totals.
- A buyer can check in twice in one morning, before and after 07:00, and earns coins twice.
- The first day of a range on the seller's analytics page starts in the middle of the day.

## What Changes

- A business day is a calendar day in `Asia/Ho_Chi_Minh`. Stored times stay UTC. `packages/go/pkg/vntime` holds the day and the Monday for every Go service.
- `analytics` cuts revenue days, cohort days and cohort weeks in Vietnam time. The query alone moves the start of the window to its Monday; before, the handler and the query both did.
- `forecast` reads and predicts Vietnam days.
- `CheckIn` in `engagement` stores the Vietnam date.
- The ranges of `/seller/analytics` are whole Vietnam days, today included.
- The README of `analytics` lists the technical days that stay UTC.

## Capabilities

### New Capabilities
- `vietnam-business-day`

### Modified Capabilities
- `order-facts`, `analytics-experiment-reports`, `demand-forecast-job`, `docs-ai-data-contract`, `seller-demand-forecast-card`

## Impact

`packages/go`, `analytics`, `forecast`, `engagement`, `apps/seller`, `e2e`, and comments in `contracts`. No new field, table, event, setting or schedule.

## Non-goals

- The GA4 import and comparison stay on UTC days. A GA4 export day follows the time zone of the property, and there is no real property yet.
- The daily charts and the judge agreement of `eval` and the training snapshots stay on UTC days.
- The reward caps of `referral` already use Vietnam time.

## Non-functional requirements

- The day is a fixed shift of 7 hours in SQL, because Vietnam has no summer time. DuckDB needs no time zone extension and the images need no time zone data.
- The report calls keep their limit of 2 s at the 95th percentile: the shift is one addition per row that is already read.
- Two runs of the forecast over the same export and `AS_OF` still give the same numbers.

## Data classification

No new data is collected, stored, logged or sent. `checkins.day` and `loyalty_accounts.last_checkin` keep their class (activity of a user) and hold the Vietnam date.

## Threat model

| Threat | Mitigation |
|---|---|
| Tampering: a buyer earns coins twice in one day around the change of the day | the server computes the day from its own clock, and the primary key of `checkins` is user and day |
| Tampering: a caller chooses the time zone or the day | no request field and no setting carries one |
| Information disclosure: a shifted window shows figures of another seller | the seller filter and the access rules are unchanged |

Residual risk: past figures move once between neighbouring days, and an open streak can jump on the day of the change. There is no real data.

## Rollout and rollback

No migration and no order of deployment. A rollback moves the days back.
