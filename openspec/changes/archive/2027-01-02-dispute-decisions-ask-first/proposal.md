## Why

Refusing a dispute and ruling for the seller are sent with one click, a refusal also from the list. Both close the dispute for good, while a ruling for the buyer already asks first.

initiative: ui-system

## What Changes

- "Từ chối" and a ruling for the seller first show the confirmation that a ruling for the buyer has.
- The confirmation takes the focus, "Hủy" gives it back, and a changed ruling, note or amount closes it.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `dispute-cases-ui`: which decisions ask first.

## Impact

`apps/admin` (`DisputeCasesPanel`), one browser step of the customer care team. No contract change, no migration.

## Non-goals

- A shared `ConfirmDialog` (wave 3 of the plan).
- The texts of `order` and `payment` and what a ruling moves.

## Non-functional requirements

- No call is added or changed; a decision still sends one request.
- The confirmation is reached with the keyboard and has no axe violation.

## Data classification

none: no data is read, written or moved differently.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Decision of a dispute | Tampering: one wrong click closes a dispute | The call is sent only after "Xác nhận" |
| Right to decide | Elevation of privilege: the confirmation is taken for a check | `dispute.decide` is still checked by the server action and by `engagement` |

## Rollout and rollback

Released with the admin app alone; a fault is fixed forward.
