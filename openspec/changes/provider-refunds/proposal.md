## Why

Every refund of an online payment is only a row in our own ledger: no money goes back to the buyer. Money that arrived for a cancelled
order, twice, or with a wrong amount waits in `unmatched_money`, where nobody sees it. A real provider cannot be connected like this.

## What Changes

- A refund of a payment that came through a provider, and all money that fits no order, is sent back through the provider and followed
  until it arrives (`provider_refunds`).
- The provider port gains `Refund` and `QueryRefund`. A sweep sends due refunds with growing waits, always under the same id, and asks the
  provider before it sends again.
- After 10 failed tries an admin decides on the new tab "Hoàn tiền" of the payout screen: send again, or record that the money was paid by
  hand. Both are audited as `payment.refund_resolve`.
- `PaymentRefund.provider_status`: the buyer reads "Đang chuyển tiền về" or "Đã chuyển tiền về" on the order.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `payment-cumulative-refunds`: refunds go back through the provider.
- `return-refund-settlement`: the refund of a return does too.
- `payment-access-control`: who sees and decides provider refunds.
- `edge-route-policy`: two admin procedures.
- `audit-query-contract`: one more action.
- `admin-payout-queue-ui`: the tab "Hoàn tiền".
- `ui-orders`: the order detail shows the transfer.

## Impact

`contracts/platform/{payment,audit}/v1` (additive), `contexts/payment/payment` (migration `0005_provider_refunds`, setting
`PAYMENT_REFUND_MAX_WAIT`), `packages/go/pkg/auditx`, `edge/gateway`, `apps/admin`, `apps/buyer`, `packages/web/contract`, the e2e overlay. The
open change `referral-review` names the size of the audit catalogue; its number follows.

## Non-goals

- The seller is charged when the refund is decided, as today, not when the provider confirms it.
- A failed transfer undoes neither the order nor the return.
- No message to the buyer when the money arrives.

## Non-functional requirements

- The provider is called outside every database transaction, at most 20 seconds per call, and a claimed row belongs to one replica for 2
  minutes.
- 10 tries take about 8.5 hours with the default settings.

## Data classification

pii (indirect): order ids and provider transaction ids, shown to an admin only. The note of an admin is free text of at most 200 characters.
The admin is stored as a fingerprint. No bank account or card data is stored.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money | Tampering: a refund is sent twice | One id per refund on every try; stored as sent before the call; the provider is asked before a new send |
| Money | Tampering: refunds exceed the payment | The sum is checked under the lock of the receipt |
| Money | Repudiation: an admin pays by hand and the provider pays too | The provider is asked first; no answer means no decision; every decision is audited first |
| Admin calls | Elevation of privilege | Scope `admin` at the edge and in the service |

## Rollout and rollback

Migration, `payment`, the gateway, then the apps. Refunds made before the migration stay ledger rows. The rollback is the previous version;
rows that are not finished wait until the new version runs again.
