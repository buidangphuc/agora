## Why

The buyer's form asks for an amount of money and shows no product. It offers neither "chưa nhận được hàng" nor "hư hỏng". Seller and staff read "Trả hàng" and an amount, and cannot see which goods come back. The seller has no way to say what can be sold again. `order` answers all of this after `returns-name-their-lines`.

initiative: money-flows

## What Changes

- The return form asks for the kind, the reason and the units of each line, or for an amount without goods. It shows the quote for exactly that and computes nothing. It says that an amount without goods holds no shipping fee and rules out a later return, and turns the choice of a return off when such a claim stands.
- A lost answer does not lose the request: the form and its key outlive a failed read of the page, and a repeat makes no second claim.
- Buyer, seller and staff read the returned lines on the card. A claim without goods has its own title.
- The seller gets "Nhập lại kho" with one number for each line.
- The source test for rules in the apps learns three more patterns.
- The e2e suite claims units or an amount without goods, and gets two scenarios.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `undo-screens`: the lines on the card, the quote of the form, the offer of a return, the lost answer.
- `ui-orders`: the fields of the return form.
- `seller-return-refund-ui`: the goods that come back.
- `goodwill-refunds`: a goodwill refund in cash is told by its own kind, now that buyers can claim without goods.
- `dispute-cases-ui`: the confirmation of a ruling for the buyer names the other open claim that stops it.

## Impact

`apps/buyer`, `apps/seller`, `apps/admin`, `e2e`, `packages/web/contract/src/views/no-own-rules.test.ts`, the plan of the initiative and two decision records. No service, no proto.

## Non-goals

- The settlement card of the seller's order page (M8), everything below `features/dispute` and the dispute queue (M7).
- A goodwill form in the seller app, pictures with a claim, a button for staff to answer about the stock.
- A picture of each product on the card; the name and the variant say which one it is.

## Non-functional requirements

- The form works at 375 px with 20 lines: the list scrolls, the amount and the button stay in reach of the keyboard.
- A change of units asks for one quote, 400 ms after the last change.
- No new colour and no component outside the shared packages.

## Data classification

personal data: the note and the lines of the buyer, as the pages show them today. No person and no note in a URL or a log of the browser.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of the seller | Repudiation: the buyer sends twice after a timeout | The key belongs to the content of the form and lives above the branches of the page |
| Trust of the buyer | Tampering: the page shows an amount that is not the one of the decision | Only amounts of the quote for exactly this content; the source test refuses sums and products in the apps |
| Stock | Spoofing: a button reports goods back without a word of the seller | The fields start empty, and the answer is sent only when every line has one |

## Rollout and rollback

Gateway and apps after `order`, in the same release. The apps need the new `order`; an older form is refused by it. A fault is fixed forward.
