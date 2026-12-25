## ADDED Requirements

### Requirement: The product page shows the reply of the shop
A review with a reply SHALL show it under the comment as "Phản hồi của shop" with its date, as plain text. A review without a reply SHALL show nothing in its place.

#### Scenario: Seller reply: The product page shows the reply
- **WHEN** a buyer has reviewed a completed order and the seller replies on the reviews page of the listing
- **THEN** the product page shows the reply under the review, the seller page offers no second reply, and a reply with a phone number was refused before
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/review_reply.feature` `Seller reply: The product page shows the reply`

#### Scenario: Markup in a reply is shown as text
- **WHEN** a reply holds markup, and another review has no reply
- **THEN** the markup is shown as text, and the other review has no reply block
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `shows the reply of the shop as text`

### Requirement: Sellers read and answer the reviews of a listing
`/seller/{id}/reviews` SHALL list the visible reviews of one listing of the seller, newest first, 10 per page, each with its reply or a form for one. The form SHALL say that a reply cannot be changed later. Only the seller who owns the listing SHALL see the page. The product table SHALL link to it.

#### Scenario: The seller answers a review
- **WHEN** a seller opens the page and sends a reply
- **THEN** the action trims it, calls the gateway once and reads the page again; a review that has a reply shows it without a form
- **VERIFIED BY**: `apps/seller/src/features/reviews/ReviewReplyForm.test.tsx` `sends one trimmed reply`, `apps/seller/src/app/seller/[id]/reviews/page.test.tsx` `lists the reviews with a reply or a form`

#### Scenario: A refused reply is explained
- **WHEN** the gateway refuses the text, the reply exists already, or the call fails
- **THEN** the form stays open with a Vietnamese text for each case and keeps what was typed
- **VERIFIED BY**: `apps/seller/src/features/reviews/actions.test.ts` `explains each refusal`

#### Scenario: Another seller gets no page
- **WHEN** the listing belongs to another seller, or the caller has no seller scope
- **THEN** no review is read and no form is shown; a guest is sent to the login
- **VERIFIED BY**: `apps/seller/src/app/seller/[id]/reviews/page.test.tsx` `reads no review for another seller`
