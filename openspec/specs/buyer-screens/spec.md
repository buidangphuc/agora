# buyer-screens Specification

## Purpose
Defines the shared behaviour of the buyer screens: readable text, touch sizes, confirmations, failed reads and the place of a dispute.

## Requirements

### Requirement: A buyer confirms what cannot be undone in one dialog

Clearing the cart, confirming the receipt of goods, confirming received cash, deleting an address, deleting a shared link and revoking a session SHALL ask in the shared `ConfirmDialog`, with a verb on the button. A failure SHALL stay in the dialog until it is solved or the dialog is left.

#### Scenario: Clearing the cart asks in a dialog

- **WHEN** the buyer taps "Xóa tất cả"
- **THEN** nothing is cleared before "Xóa giỏ hàng", and "Hủy" sends nothing
- **VERIFIED BY**: `apps/buyer/src/features/cart/ClearCartButton.test.tsx` `asks in a dialog, is busy while pending, then toasts and closes`, `does nothing when the confirmation is declined`

#### Scenario: A refused action stays in the dialog

- **WHEN** a confirmed action is refused
- **THEN** the dialog stays open with the error and no error toast
- **VERIFIED BY**: `apps/buyer/src/features/cart/ClearCartButton.test.tsx` `keeps the dialog with the error on failure`; `apps/buyer/src/features/address/address.test.tsx` `a failed delete keeps the confirm open with the error`; `apps/buyer/src/features/order/ConfirmReceiptButton.test.tsx` `Order lifecycle: a refused confirm shows the server error - keeps the dialog with the action error`

### Requirement: A failed read looks the same and can be tried again

A read that failed on a buyer screen SHALL be drawn by the shared `ErrorState` with "Thử lại", which is busy while the screen is read again. The search results, the home feed and the shop page are exceptions: they keep their own alert and retry through a link that works without JavaScript.

#### Scenario: A failed read offers a retry

- **WHEN** a read of a screen fails
- **THEN** the screen names what failed and "Thử lại" reads again
- **VERIFIED BY**: `apps/buyer/src/components/ReadFailure.test.tsx` `shows what failed and reads again on Thử lại`, `keeps Thử lại busy while the page is read again`; `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `[Dispute list failure leaves the order page intact] shows only the error text when the load failed`

### Requirement: Buyer screens are readable and easy to touch

Chat messages, composers and inputs SHALL use the body size `text-base`, and the controls of the chat, the assistant, the bundle, the check-in and the follow button SHALL be at least 44 px high.

#### Scenario: The chat reads at body size

- **WHEN** a conversation is drawn
- **THEN** messages and inputs use `text-base` and the controls are 44 px
- **VERIFIED BY**: `apps/buyer/src/features/chat/ChatView.test.tsx` `reads at body size and gives each control 44 px`

#### Scenario: The assistant reads at body size

- **WHEN** the assistant answers
- **THEN** text uses `text-base` and vote, follow-up and send controls are 44 px
- **VERIFIED BY**: `apps/buyer/src/features/assistant/AssistantChatView.test.tsx` `reads at body size and gives each control 44 px`

#### Scenario: Small buttons are 44 px

- **WHEN** the bundle, check-in and follow buttons are drawn
- **THEN** none is below 44 px, and a follow that fails shows the generic message
- **VERIFIED BY**: `apps/buyer/src/features/shop/AddBundleButton.test.tsx` `is 44 px high`; `apps/buyer/src/features/engagement/LoyaltyWidget.test.tsx` `has a 44 px check-in button`; `apps/buyer/src/features/engagement/FollowSellerButton.test.tsx` `is 44 px high and shows the shared generic text`

### Requirement: A shopper reads plain words

The screens of the buyer app SHALL name no technology to a shopper, except the notice banner of the shell, whose text belongs to the legal work, and SHALL use the shared generic error message where it has no words of its own.

#### Scenario: No developer words or hand-typed generic sentence

- **WHEN** the screens of the buyer are read
- **THEN** they do not hold developer words and fail the check for a generic sentence of their own
- **VERIFIED BY**: `apps/buyer/src/app/wording.test.ts` `types no generic sentence of its own`, `shows no developer words to a shopper`; `apps/buyer/src/features/assistant/AssistantChatView.test.tsx` `speaks to a shopper, without developer words`

### Requirement: Checkout is not left busy

The pending state of checkout SHALL end when the place-order form goes away.

#### Scenario: The form goes while an order is placed

- **WHEN** the form unmounts while the order is pending
- **THEN** the bar button is no longer busy
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `goes back to idle when the form is gone`

#### Scenario: The order succeeds after the form went

- **WHEN** the pending order succeeds after the form unmounted
- **THEN** the bar button stays idle
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `goes back to idle when the form is gone`

### Requirement: The checkout names itself

`/checkout` SHALL have one level-1 heading, "Thanh toán đơn hàng", also when it shows a notice in place of the steps. Its loading skeleton SHALL draw the same heading.

#### Scenario: The heading of the checkout

- **WHEN** the buyer opens `/checkout`
- **THEN** the page has one level-1 heading, also when it does not show the steps
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `names the page with one level-1 heading`
