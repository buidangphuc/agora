# admin-decisions Specification

## Purpose
Defines how staff confirm a decision that moves money, closes a case or blocks a person: the reason code, the amount, the evidence and the answer.

## Requirements

### Requirement: A money decision asks first in one dialog

A decision of staff that moves money or closes an order, a return, a dispute, a cash claim, a hold or a refund SHALL run only from the shared confirm dialog, which SHALL stay open with the error when the call is refused. The one exception is a payout that someone else already resolved: its dialog closes, says so and reads the list again (`admin-payout-queue-ui`). A provider refund or a cash flag that was settled elsewhere keeps its dialog, and the list is read again when it is closed.

#### Scenario: Admin decisions: A refund is sent again only after a confirmation
- **WHEN** a member of staff clicks "Gửi lại" on a failed provider refund
- **THEN** nothing is sent until "Xác nhận gửi lại"
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `asks before it sends the refund again`

#### Scenario: Admin decisions: A refund settled elsewhere stays in sight
- **WHEN** a provider refund was settled elsewhere and the call is refused
- **THEN** the dialog stays open with the error, and closing it reads the list again
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `keeps the dialog on a refund settled elsewhere and reads the list on close`; `apps/admin/src/features/admin/refundActions.test.ts` `reports a refund as handled and leaves the reload to the dialog when it is %s`

#### Scenario: Admin decisions: A return is rejected only with a reason
- **WHEN** no reason is chosen in the dialog of a rejection
- **THEN** the confirmation is disabled, and with a reason it rejects
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `rejects only with a chosen reason`

### Requirement: A refund decision shows what comes back

The dialog of an approval, an immediate refund and a goodwill refund SHALL show the shared refund quote with the goods, the shipping part and the platform voucher taken back. The confirmation of an approval and of an immediate refund SHALL stay disabled until the quote is shown.

#### Scenario: Admin decisions: The refund is shown before it is decided
- **WHEN** a member of staff approves or refunds a return
- **THEN** the dialog names the shipping part and the platform voucher, and a refusal keeps it open
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `shows what is refunded before %s`

#### Scenario: Admin decisions: A return is not approved without its figure
- **WHEN** the quote of an approval cannot be read
- **THEN** "Xác nhận duyệt" is disabled
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `does not approve without its figure`

#### Scenario: Admin decisions: A goodwill refund shows its quote
- **WHEN** a member of staff confirms a goodwill refund
- **THEN** the quote is shown and the reason code is sent
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `shows the quote and sends a reason code`

#### Scenario: Admin decisions: A refund is not confirmed without its figure
- **WHEN** the quote of an immediate refund cannot be read
- **THEN** the confirmation is disabled and no amount is shown until a retry succeeds
- **VERIFIED BY**: `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `confirms a refund with the amounts of the quote`

### Requirement: A closed case and a hand refund carry a reason code

Closing a cash claim or a dispute hold, a goodwill refund and a refund paid by hand SHALL send a code of their list, and SHALL require the note only for "Khác". The app SHALL refuse an unknown code before the call.

#### Scenario: Admin decisions: A cash claim is closed with a code
- **WHEN** a member of staff closes a cash claim
- **THEN** the confirmation waits for a code, and for a note with "Khác"
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `sends a reason code and wants a note only for other`

#### Scenario: Admin decisions: A hold is closed with a code
- **WHEN** a member of staff closes a dispute hold
- **THEN** the code and the note are sent
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `sends a reason code with the note`

#### Scenario: Admin decisions: A refund paid by hand has a code
- **WHEN** a member of staff records a refund paid by hand
- **THEN** the confirmation waits for the bank reference and a code, and both are sent
- **VERIFIED BY**: `apps/admin/src/features/decisions.test.tsx` `records a payment by hand with a reason code`

#### Scenario: Admin decisions: An unknown code is not sent
- **WHEN** a server action gets no code or a code outside the list
- **THEN** no call is made
- **VERIFIED BY**: `apps/admin/src/features/finance/goodwillActions.test.ts` `checks the values before a call`; `apps/admin/src/features/orders/actions.test.ts` `sends no close without a note or with a long one`; `apps/admin/src/features/undos/actions.test.ts` `sends no empty id and no bad note`

### Requirement: A blocking decision asks first

Banning or suspending an account, suspending a shop, hiding or showing a review, rejecting an AI answer, deciding a listing or an identity submission, closing a cash flag and handing an order over SHALL run only from the shared confirm dialog.

#### Scenario: Admin decisions: A ban names the account and keeps the form
- **WHEN** a member of staff submits a ban and the call is refused
- **THEN** nothing was sent before the confirmation that names the account, and the typed note stays
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `names the user and the new status before a ban is sent, and keeps the form on a refusal`

#### Scenario: Admin decisions: A shop is suspended with a code
- **WHEN** a member of staff suspends a shop with "Khác"
- **THEN** the confirmation waits for the note, and the code and the note are sent
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `suspends a shop only with a reason code, and a note for Khác`

#### Scenario: Admin decisions: A review is hidden with a code
- **WHEN** a member of staff hides a review
- **THEN** the confirmation waits for a code, which is sent
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `hides a review with a reason code`

#### Scenario: Admin decisions: An AI answer is rejected with a code
- **WHEN** a member of staff rejects an AI answer
- **THEN** the confirmation waits for a code, which is sent
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `rejects an AI answer with a reason code`

#### Scenario: Admin decisions: A flag and a hand-over are confirmed
- **WHEN** a member of staff closes a cash flag without a note, or hands an order over
- **THEN** the flag cannot be confirmed, and the order is handed over only after the confirmation
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `asks before a COD flag is closed and before an order is handed over`

### Requirement: Staff see the facts of a case on the page

The admin app SHALL show the pictures and the description of a listing to moderate with a link to its staff page, identity documents on the page, and the signed pictures of dispute evidence.

#### Scenario: Admin decisions: A listing is read before it is approved
- **WHEN** the queue holds a listing with a picture and a description
- **THEN** both are shown with a link to `/admin/listings/[id]`, and approval asks first
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `shows pictures, description and a link on a listing to moderate, and asks before approving`

#### Scenario: Admin decisions: Identity documents are opened before approval
- **WHEN** a submission has two documents, one a picture and one not
- **THEN** each is shown on the page, and approval without both fails: "Duyệt" stays disabled
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `shows identity documents on the page and approves only after all were opened`

#### Scenario: Admin decisions: A member who may not open documents still decides
- **WHEN** a member has `kyc.decide` and not `kyc.open_document`
- **THEN** no document is offered and "Duyệt" is usable and asks first
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `lets a member who may not open documents approve as before`

#### Scenario: Admin decisions: Evidence is seen as pictures
- **WHEN** a dispute has signed evidence links
- **THEN** each is shown as a picture and no storage key is shown as text
- **VERIFIED BY**: `apps/admin/src/features/blockingDecisions.test.tsx` `shows the evidence of a dispute as pictures`
