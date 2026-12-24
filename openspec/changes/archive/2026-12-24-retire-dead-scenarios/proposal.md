## Why

Sixteen scenarios of the main specs name a test that no longer exists, because the behaviour changed. Other specs already say how it
works now: `order-service-runtime` forbids a mode without a dependency, `ai-assistant-grounding` forbids the demo catalog,
`order-receipt-completion` lets only a rejected return be escalated, `seller-server-paging-ui` counts orders to ship by status, and
`checkout-coherence-ui` takes every checkout figure from the preview. No test can prove the old scenarios, so
`tools/asdlc/spec_proofs.py` reports them.

## What Changes

- `order` without an address or audit client: the scenarios now say that it does not start. Those of a checkout without a promotion
  client go.
- The scenarios of the assistant on the RAG store and the demo catalog go.
- The scenario of a dispute on a return that the seller never answered goes. The sweep approves such a return.
- The Go SDK scenarios follow the code: a transient outbox failure never parks a row, a batch has a retry window and no attempt limit
  by default, and `SchemaSQL` only creates a table.
- The checkout scenarios on `CalculateShippingFee` go, and the requirement names `PreviewCheckout`.
- The "Cần gửi" figure is the count of pending plus paid orders.

A requirement that loses a scenario gets a new title, because the openspec tool refuses a MODIFIED block without all its scenarios.
No product code changes.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `advertised-price-ui`: checkout figures come from the preview.
- `ai-assistant`: the requirement on the RAG store and the demo catalog is removed.
- `dispute-escalation`: no escalation of an unanswered return.
- `go-platform-sdk`: outbox retry, batch retry window and `SchemaSQL` as built.
- `order-address-eta`, `order-advertised-price`, `order-dispute-refund`, `order-multishop-checkout`: no mode without a client.
- `order-lifecycle-ui`: the to-ship figure counts pending plus paid orders.

## Impact

- `openspec/specs` when the change is archived, and the `FEATURES.yaml` of the owning units.

## Non-goals

The requirement "The local stack runs the assistant grounded by default" of `ai-assistant`, which names no proof.

## Non-functional requirements

None. The change edits specs only.

## Data classification

No data is collected, stored or logged.

## Threat model

- A removed scenario could hide a check that still matters. Every fail-closed case that is left has its own scenario and test: a missing
  upstream address stops the start of `order`, and an outage of audit, identity or promotion refuses the call.
