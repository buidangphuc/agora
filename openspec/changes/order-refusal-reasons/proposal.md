## Why

The buyer app picks its checkout and return recovery flows by looking for English words in team-order messages, so a
reworded message silently breaks them. About forty other server actions of the buyer and seller apps show the backend
message, English with a Connect code prefix, to a Vietnamese user.

## What Changes

- team-order requires go-sdk v1.2.0 and gives every cart, checkout, order status, shipment and return refusal that a user
  can hit a stable `ErrorInfo` reason with domain `team-order`. Codes and messages stay as they are.
- The out-of-stock error no longer holds the listing title and the promotion error no longer holds the voucher code,
  because the SDK logs the error behind a reason.
- The buyer and seller apps choose the text of a team-order refusal by its reason. Refusals that had no Vietnamese text
  get one.
- Every other server action error that showed the backend message shows one generic Vietnamese message.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `order-service-runtime`: refusals carry a stable reason.
- `frontend-quality`: server actions never show backend error text.
- `checkout-coherence-ui`, `advertised-price-ui`, `order-lifecycle-ui`: recovery flows follow the reason.
- `referral-service`: an unknown code has its own Vietnamese text on the referral page.
- `seller-marketing-hub`, `seller-shop-customisation-ui`, `frontend-referral-invite`: a refusal without its own text is
  generic.

## Impact

- `contexts/ordering/order/internal/rpc`, `internal/order`, `go.mod`.
- `team-frontend/src/lib/action-error.ts`, `features/order/refusals.ts` and the server actions; the same two modules in
  `team-frontend-seller`.
- The gateway already forwards the first `ErrorInfo` of an upstream status (`toConnectErr`), so it does not change. The
  admin app shows no backend message and does not change.

## Non-goals

- Reasons for other services. `registerAction` still reads the identity message for a stale terms version.
- A reason per kind of voucher refusal: team-promotion reports those as free text. The `reason` of a
  voucher preview (`valid = false`, a successful response) therefore still reaches the buyer as written, in English for most
  refusals; `promotion-admin-vouchers` V28b and `checkout-coherence-ui` specify that text today.

## Non-functional requirements

- Compatibility: codes and messages are unchanged, so an app that is not upgraded works against the new service. An
  upgraded app against an old service shows the generic message; the backend still refuses the order. Deploy team-order
  first to keep the price and address recovery without a gap.
- Operability: each refusal is logged once at Info with method, code and reason. The former Warn record "voucher rejected"
  is replaced by it.
- Performance: one small detail on the error path only.

## Data classification

No new data is collected or stored. The reason is a constant. Listing titles and typed voucher codes, which can hold
contact data, are removed from the errors that are now logged.

## Threat model

- Information disclosure to the user: backend error text no longer reaches the browser through server actions, apart from
  the two texts written for users. The voucher preview `reason` also still reaches it; it is a fixed text about the voucher
  and holds no internal detail.
- Information disclosure through logs: the errors behind the reasons were checked; they hold listing, order, reservation and
  saga ids, amounts and fixed upstream texts, no user id and no contact data.
- Spoofing: the apps accept a reason only with domain `team-order`, from the gateway response on the server side.
