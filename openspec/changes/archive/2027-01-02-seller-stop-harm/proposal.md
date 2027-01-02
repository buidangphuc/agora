## Why

The seller app lets a seller do harm. Printing an order from its page also prints the commission and the net amount, which then lie in the parcel. The order list ships with one tap, also offers it for an online order that waits for its payment, which `order` refuses, and a refused return action closes its dialog, loses the input and tells the reason only in a toast.

initiative: ui-system (wave 0, W0-C)

## What Changes

- In print only the packing slip is shown, on the order page and on the print page; the returns tab inside it is hidden.
- The list asks before a hand-over, as the order page does, and the dialog names the order.
- The hand-over is offered only for a paid order or a cash order that waits.
- A failed return action keeps its dialog with the input and the error. The error of an approval stands in its card. A refusal of the hand-over or of a return brings no toast.
- A call without an answer is a failure that says so.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ui-seller`: print, hand-over from the list and the page.
- `seller-return-refund-ui`: failures of the return actions.

## Impact

`apps/seller`, `e2e`. No service, no contract.

## Non-goals

- A shared `ConfirmDialog` (wave 3), one error component (wave 4), the other toasts of the seller app.

## Non-functional requirements

- The print rule is one CSS rule that needs no list of things to hide; a new block on the page is hidden without a change.
- Dialogs and errors keep their roles (`dialog`, `alert`), so a screen reader announces them.
- No new component, colour or dependency.

## Data classification

personal data: the recipient, phone and address on the packing slip, as today.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Commission and net amount of the seller | Information disclosure: printed with the slip and read by the buyer | Everything outside the slip is hidden in print |
| An order | Tampering: shipped by a mistaken tap | A confirmation that names the order |
| Money of a return | Repudiation: a refused action is taken for done | The dialog stays open with the error until it is solved or closed |

## Rollout and rollback

The seller app alone. A fault is fixed forward.
