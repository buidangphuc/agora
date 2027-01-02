## Why

On a phone the buyer header keeps the desktop rows, some of its controls do nothing or lead elsewhere than their label
says, controls are below 44 px, checkout shows two buttons for one action, and three hand-made bottom bars overlap the
chat bubble.

initiative: ui-system (round R2, BUYER-SHELL)

## What Changes

- Below `md` the header is one row: menu, search, cart. The rest is in the menu.
- Cart, checkout and product use `BottomBar`; the page body and the chat bubble read its height.
- A checkout step has one main action below `lg`.
- Dead header entries, social placeholders and misleading footer links are removed. A shop voucher links to its shop;
  a platform voucher has no "Dùng ngay", since no page applies a code from its address.
- Header, consent and product bar use the layer scale of the tokens.

## Capabilities

### New Capabilities

- `buyer-phone-shell`: the shell of the buyer app on a phone.

### Modified Capabilities

- `cart-selection-ui`: the chat bubble stands above the bar in place of being hidden.
- `ui-discovery`, `promo-vouchers`: the link of a voucher card.

## Impact

`apps/buyer`, `packages/web/config` (`shop.css`), `packages/web/ui` (`BottomBar` takes a test id and can leave out its
spacer). No service, no contract.

## Non-goals

- The notice and the cookie box (`notice-and-cookie-compact`).
- Touch sizes inside screens and dispute layout (`buyer-screens`).

## Non-functional requirements

- Header and footer controls are at least 44 px high.
- At 375 px no page scrolls sideways and the bar covers no content.
- No new dependency.

## Data classification

The menu shows the name of the signed-in buyer, as the header did. No new personal data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The sign-out control | Denial of service: it is lost on a phone | It is in the menu and a test opens the menu to find it |
| The link of a shop voucher | Tampering: a seller id builds a path | The id comes from the promotion service and stays under `/shop/` |

## Rollout and rollback

Released with the buyer app. A fault is fixed forward.
