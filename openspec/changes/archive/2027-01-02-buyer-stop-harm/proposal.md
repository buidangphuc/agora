## Why

The buyer app harms in four places. "Mua Ngay" on a card of the assistant opens the checkout of whatever was in the cart. On a phone the cart shows none of its notices, so the buy button is disabled without a reason. The chat bubble lies over the cart bar. The chat says "Trực tuyến" with a green dot and no data stands behind it.

initiative: ui-system

## What Changes

- The assistant card: "Mua Ngay" puts one unit of that listing into the cart and opens the checkout of that line. A listing with variants or without stock opens its page. A guest goes to the login.
- The cart bar below `lg` shows why it cannot buy, as the card on desktop does, and "Hãy chọn sản phẩm để mua" is new.
- The chat bubble is not drawn below `lg` on a page with the cart bar or the checkout bar.
- The chat shows no presence.

## Capabilities

### Modified Capabilities
- `buyer-ai-surfaces-ui`: the click on a card, and the purchase from it.
- `ai-interaction-events`: "Mua Ngay" is a button, not a link.
- `cart-selection-ui`: the notices of the phone bar and the place of the chat bubble.
- `chat-service`: no claim of presence.

## Impact

`apps/buyer`, `packages/web/config` (one rule of `shop.css`), `e2e`. No service, no proto, no migration.

## Non-goals

- `ConfirmDialog`, toasts and the other components of later waves.
- A refusal in the order service for a line of a listing with variants that names none.
- Presence of users.

## Non-functional requirements

- A click on "Mua Ngay" reads the listing once and adds once. Nothing is read before a click.
- A failed read or add leaves the cart as it was and shows the reason on the card.

## Data classification

No personal data is added. The events of the click carry listing ids, price and category, as the product page does.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Cart of the buyer | Tampering: a changed listing id is sent to the server action | `order` reads the listing and prices the line itself; the action adds to the cart of the session only |
| Refusal text | Information disclosure: text of a service reaches the page | The action answers fixed Vietnamese texts |
| Login return | Spoofing: an open redirect after the login | `loginPath` builds a path of this app |

## Rollout and rollback

One release of `buyer`. A fault is fixed forward.
