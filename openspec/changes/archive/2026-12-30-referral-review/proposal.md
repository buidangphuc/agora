## Why

A referral reward is released when the return window ends, whatever the order was. A seller can invite an account of their own, sell it one cheap
order and collect the reward. Xu will soon be worth money, so a suspicious reward must wait for a person. The inviter also hears nothing when a
reward arrives.

## What Changes

- `referral` computes four signals when a reward is due: own shop, many first orders in one shop, a burst of sign-ups, an order below the reward.
  One signal is enough to set the reward to the new status `HELD` instead of releasing it.
- Admins list held rewards and decide `RELEASE` or `VOID` with a note, in a new tab "Thưởng giới thiệu" of the cases screen. Each decision is
  audited first as `referral.reward_resolve`.
- `notification` consumes `referral.events` and tells the inviter about each released reward.
- The buyer page shows a held reward as "Đang xem xét", without the reason.
- Erasure ends held rewards of an erased inviter and clears the ids of an erased seller or admin.

## Capabilities

### New Capabilities
- `admin-referral-review-ui`: the tab in the cases screen.

### Modified Capabilities
- `referral-service`: hold, list and resolve.
- `referral-user-erasure`: held rewards, seller and admin ids.
- `edge-route-policy`: two admin procedures.
- `audit-query-contract`: one more action, 31 in all, and the target type `referral_reward`.
- `buyer-notifications`: the reward notification.
- `frontend-referral-invite`: the text of a held reward.

## Impact

- `contracts/platform/{referral,audit}/v1`, `contexts/growth/referral`, `contexts/messaging/notification`, `edge/gateway`, `apps/admin`,
  `apps/buyer`, `packages/go/pkg/auditx`, `infra/compose`, `units.yaml`.
- `referral` calls `audit`, a new edge of the context map. Migration `0005_reward_review` of `referral_db`.
- `ReferralRewardReleased` keeps its fields.

## Decisions

- Nothing is penalised automatically. The check runs at release, when the order and the group around it are known.
- A held reward is part of `pending_xu`, so that the total matches the rows the inviter sees.
- The signals run before the caps: a suspicious reward is in the queue on the day it is due, even when the inviter is at the daily cap.
- `signup_burst` looks only at spans that hold the invited account of this reward, so that an old burst does not hold every later reward.
- A reward voided by a return does not count for `same_shop`; one voided by an admin does.
- The admin's note is 1 to 500 characters, as for reports.

## Non-goals

- Signals from a shared address, device, phone or IP: `referral` would receive new personal data, which needs the DPO first.
- A signal on unconfirmed cash-on-delivery orders, and automatic penalties.
- Helm values and network policies under `infra/gitops`, which another branch rewrites.

## Non-functional requirements

- Performance: two more indexed reads per due reward, inside the sweep.
- Operability: both limits are settings that are checked at start.
- Availability: a resolve needs `audit`; listing and the sweep do not.
- Compatibility: additive contract. Rows made before the migration have no order total and skip `small_order`.

## Data classification

- `referral_rewards.seller_id` and `resolved_by` (user ids): personal. Purpose: fraud check and proof of the decision. They are cleared when that
  user is erased. `referee_id` and `user_id` stay as the ledger, as before (DPO questions P1-09.5, P2-TL-LAW.4 and P2-TL-LAW.5).
- `order_total`, `signals`, `resolution`: internal. `note`: internal free text of an admin; the admin is asked not to write personal data in it.
- The notification holds the inviter's id and the amount, and is deleted with the user. It does not name the invited account.
- Privacy review: no new field leaves the platform, the inviter does not learn why a reward waits, logs hold no user id. Open for the DPO: the
  retention of `referral_rewards`, which this change does not alter.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Reward decision | Elevation of privilege: a buyer releases the own reward | scope `admin` at the edge and in the service, pinned policy set |
| Reward decision | Repudiation | audit event first, refused when audit is down; admin and note stored |
| Rewards | Tampering: two decisions, or a decision against a return | compare-and-set on the status |
| Signals | Information disclosure: the inviter learns how to avoid them | the inviter sees only "Đang xem xét" |
| Queue | Spoofing: a client sends its own principal | the gateway sets the principal, as for every route |
