# ADR-0025 — Payment provider port and callbacks

**Status:** Accepted · **Date:** 2026-12-25 · **Amends:** ADR-0009

## Context

`payment` settled an order when the browser said so (`ProcessMockPayment`). A real provider takes the buyer to its own page and reports
the result in a signed request. That request can come twice, in parallel with our own question, hours late or never, and the order may
have been cancelled meanwhile. Money that arrived must never be lost, and one payment must never settle twice.

## Decision

1. **One port.** An adapter implements `Provider` (`contexts/payment/payment/internal/payment/provider.go`): `Start` returns the page for
   an attempt and gives the same result when it is repeated; `VerifyCallback` turns a raw request into a verified result or refuses it;
   `Ack` builds the answer the provider expects; `Query` lists the payments of an attempt. One test suite runs for every adapter.
2. **The signature is checked in `payment`.** The secret lives there. The gateway carries the raw request and holds no rule about it.
3. **An attempt covers orders, an order keeps one payment.** `payment_attempts` and `payment_attempt_items` sit on top of
   `payment_transactions`. The buyer pays once for a checkout; one order alone is an attempt with one item.
4. **Receipt first.** A paid result is committed to `provider_receipts`, unique per provider transaction id, before an order is read. The
   answer 200 means "the money is recorded", not "the order is paid".
5. **One transaction applies a receipt.** It locks the payments in id order, then the attempt, then the receipt, and decides every item
   from an order read made just before. Settled and unmatched parts always add up to the received amount. An order that is cancelled
   between the read and the lock is found by the status of its payment, or refunded by the present cancel path (ADR-0009).
6. **Unmatched money is a row, not an error.** Cancelled, already paid, no longer pending, wrong amount, second payment and unknown
   attempt each have a reason. Refunds take these rows from there.
7. **A sweep asks when the provider is silent.** It claims rows with `SKIP LOCKED`, calls the provider outside the transaction and hands the
   answer to the same code as a callback.
8. **The mock is an adapter.** It lives behind `MOCK_DATA=payment-provider`, signs its callbacks and uses the same path, so local runs and e2e
   test what a real provider will use.

9. **Refunds use the same port.** `Refund` and `QueryRefund` carry our refund id, the same on every try. A row is stored as sent before the
   call, and a sent row is asked about before it is sent again. After 10 failed tries an admin decides; paying by hand asks the provider first.

## Consequences

- A new provider is one adapter, its settings and one entry in the contract suite.
- The callback route is public. The signature is its only protection against forgery, and its rate limit is separate, because a provider
  sends everything from a few addresses.
- A buyer can be told "your payment is being confirmed" while `order` is down. A new start then offers no second page to pay.
- An attempt is asked about for up to 30 minutes after it started. Money that arrives later still settles through its callback.
- The seller is charged when a refund is decided, not when the provider confirms it.

## Alternatives

- **Apply the callback in one step.** An outage of `order` would answer an error and rely on the provider to try again; not every provider
  does, and none for a day.
- **Verify in the gateway.** It would hold provider secrets and money rules in the unit that must hold neither (`AGENTS.md`, rule 2).
- **One payment per order.** A checkout with three shops would ask the buyer to pay three times, and many stop after the first.
