## Why

Buyer screens confirm risky actions in different ways, one of them with a browser popup. Chat text is 12 px, several
controls are below 44 px, a dispute stands apart from the refund it concerns and names the buyer in the third person,
and some screens show developer words.

initiative: ui-system (round R3a, BUYER-SCREENS)

## What Changes

- Six actions that cannot be undone ask in `ConfirmDialog`.
- A failed read is drawn by `ErrorState`.
- Body size for chat, assistant and search; 44 px for the small controls.
- A dispute stands in the card of its refund, with ruling words for the buyer.
- Plain words: "Mã đơn", no technology names, the shared generic message. The footer column about the architecture goes.
- The search takes its wide form at `lg`; the bar height before hydration is 8rem; checkout ends its pending state with its form.

## Capabilities

### New Capabilities

- `buyer-screens`: confirmations, read failures, sizes and words of the buyer screens.

### Modified Capabilities

- `dispute-cases-ui`: where the buyer reads a dispute and in which words.
- `order-lifecycle-ui`: a refused receipt confirmation keeps its message; the order is read again when the dialog is left.

## Impact

`apps/buyer`, `packages/web/config` (`shop.css`), `packages/web/contract` (labels `disputeRulingBuyer`). No service, no call.

## Non-goals

- The forms (`buyer-forms`) and the words of refusals (`refusal-words`).
- Error toasts of buttons outside a dialog.

## Non-functional requirements

- Controls named above are at least 44 px high; body text is `text-base`.
- No new dependency.

## Data classification

A dispute shows the reason and resolution the buyer could already read. No new personal data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| A destructive action | Tampering: an accidental double activation | `ConfirmDialog` runs once and is locked while it runs |
| Dispute text | Tampering: markup in a reason | Rendered as text; the existing test keeps it |

## Rollout and rollback

Released with the buyer app. A fault is fixed forward.
