## Why

A buyer pays online through `ProcessMockPayment`: the browser tells `payment` whether the money arrived. No real provider works that
way. A provider takes the buyer to its own page, reports the result in a signed request that may come twice, late or never, and can
take money for an order that was cancelled meanwhile. None of this exists, so a real provider could not be connected without
rewriting the settlement. A checkout with two shops also needs two payments today.

## What Changes

- A provider port with `Start`, `VerifyCallback`, `Ack` and `Query` replaces `Settle`. One contract test suite runs for every adapter.
- New RPCs `StartPayment` (1 to 20 orders of one checkout, one amount), `GetPaymentAttempt`, `HandleProviderCallback` (internal) and
  `CompleteMockPayment` (mock provider only).
- Received money is stored as a receipt, one per provider transaction, before any order is touched. Money that fits no order becomes
  a row of `unmatched_money`.
- A sweep finishes receipts that could not be applied and asks the provider about attempts without a callback.
- The gateway takes provider requests at `/api/payments/callback/{provider}`, with its own rate limit and a log line without content.
- `ProcessMockPayment` keeps its shape and runs through one attempt and one signed callback.
- ADR-0024 records the port and the callback rules.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `payment-service-runtime`: attempts, receipts, the status check and the settings of the mock provider.
- `payment-access-control`: who may start, read, complete and report a payment.
- `edge-route-policy`: the callback route; `HandleProviderCallback` is not routed.
- `gateway-log-privacy`: the callback log line carries no query, header or body.

## Impact

`contracts/platform/payment/v1` (additive), `contexts/payment/payment` (migration `0004_payment_attempts`), `edge/gateway`, compose and
the e2e overlay. The buyer screens follow in `checkout-provider-redirect`.

## Non-goals

- No real provider and no real keys. Nothing connects to real money before refunds go back through the provider (`provider-refunds`).
- `unmatched_money` has no screen and is not sent back yet; `provider-refunds` does both.
- The gateway does not check signatures. It carries bytes.

## Non-functional requirements

- A callback is acknowledged only after its receipt is committed. An outage of `order` never loses money and never blocks the answer.
- The sweep runs every `PAYMENT_SWEEP_INTERVAL` (1 minute). An attempt is checked `PAYMENT_CHECK_AFTER` (5 minutes) after its start and
  then at the same interval until 15 minutes after it expires. Two replicas never check the same row at once.
- No provider call and no call to `order` happens inside a database transaction.
- The callback route takes 50 requests per second per address, burst 200, and at most 64 KiB.

## Data classification

pii (indirect): `payment_attempts.buyer_id`, a random id, kept like `payment_transactions.buyer_id`. Account erasure changes neither. No
card data enters the system; the buyer types it at the provider. The raw query, headers and body of a callback are never stored or logged.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Order state | Spoofing: a forged callback marks an order as paid | HMAC-SHA256 over every field, compared in constant time; a refused callback changes nothing |
| Received money | Tampering: a signed callback is sent again | The receipt is unique per provider transaction id; a repeat settles nothing |
| Received money | Repudiation: money arrives and no order takes it | Receipt first; every part of it is settled or stored in `unmatched_money` |
| Attempt | Information disclosure: another buyer reads it | Only its buyer or an admin; another caller gets `PERMISSION_DENIED` |
| Callback route | Denial of service: a flood from one address | Own rate limit and body limit; the limit of the other routes is not used up |
| Mock provider | Elevation of privilege: a buyer pays without money in a cluster | Refused without `MOCK_DATA`, which staging and prod refuse at boot |

## Rollout and rollback

Migration, then `payment`, then the gateway. The change is additive: the present buyer app keeps working. The rollback is the previous
version; the new tables stay and are not read.
