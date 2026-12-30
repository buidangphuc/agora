## Why

A buyer whose voucher is refused reads English text ("voucher expired") or a raw code (`VOUCHER_PER_USER_LIMIT`) in the cart dialog
and at checkout, because `promotion` and `order` report the refusal as free text and the buyer app shows it as written.

## What Changes

- The contract gets one closed set, `VoucherRefusal`, in its own file `voucher_refusal.proto`. `ValidateAndReserveResponse` and
  `VoucherQuote` carry it in the new field `refusal`. Their text field `reason` is deprecated and never set.
- `promotion` answers every refusal with a value of the set. A reserve without a reservation id is an error, as the handler already says.
- `order` passes the refusal of `promotion` on and adds three of its own: vouchers unavailable, not in this checkout, wrong slot.
- The buyer app shows one Vietnamese text per value, in both voucher dialogs, and a generic text for a value that it does not know.
- `packages/go/pkg/enumtext` gives a contract enum one text form. `order` uses it for the text of a refused `CreateOrder`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `checkout-contract`, `q7-referral-welcome-contract`: the closed set and the two fields.
- `voucher-scope`, `voucher-reservation-integrity`, `voucher-per-user-limits`, `promotion-admin-vouchers`: refusals by value.
- `order-multishop-checkout`: refusals of the order service by value.
- `frontend-quality`, `ui-cart-checkout`, `checkout-coherence-ui`: Vietnamese text per refusal.

## Impact

- `contracts/platform/{promotion,order}/v1`, `contexts/growth/promotion/internal/{voucher,rpc}`,
  `contexts/ordering/order/internal/order`, `packages/go/pkg/enumtext`, `packages/web/contract/src/views`, `apps/buyer`.
- The images of `promotion`, `order`, `gateway` and `buyer` are rebuilt together. The gateway forwards the message and has no code change.

## Decisions

- Package W4 planned codes as text in the existing `reason` field. The unfinished branch of package K17 already turns the same refusals into an
  enum with a new field. This change takes the form of K17, so that the refusals change once.
- Left to K17, because they need its migration or are no voucher refusals: voucher codes in upper case, typed plan limits, typed saga steps.
- `CreateOrder` keeps its reason `VOUCHER_REJECTED`, which has a Vietnamese text already.

## Non-goals

- Removing the deprecated `reason` fields from the contract.
- The refusals of flash sales.

## Non-functional requirements

- Compatibility: the contract change only adds fields. A new app against an old service shows the generic text. Nothing is in production.
- Operability: the logged error of a refused order holds the value in lower case instead of an English sentence.
- Performance: no new call and no new query.
- No database migration.

## Data classification

No new data is collected, stored or sent. A refusal is a constant.

## Threat model

- Information disclosure: backend text about a voucher no longer reaches the browser. The set tells a buyer no more than the former text did; a
  voucher of another user is still refused as not eligible, without its owner.
- Tampering: the refusal is only shown. The services still decide at reserve time.
