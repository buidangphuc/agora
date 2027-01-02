# buyer-forms Specification

## Purpose
Defines the forms of the buyer app: pictures, reason codes, limits, values read from the backend, and errors shown in place.

## Requirements

### Requirement: A buyer uploads pictures in the form

The review form and the dispute form SHALL upload each picked picture through one client: an address of `CreatePictureUpload` for the purpose of the form, then a `PUT` with the type of the file and `If-None-Match: *`. Each picture SHALL show its progress, SHALL offer a retry after a failure and SHALL be removable, within the limits of `FIELD_LIMITS`. The form SHALL send the keys and SHALL send nothing while a picture is uploading or while a picked picture has failed or was refused.

#### Scenario: Buyer pictures: A picture goes to its signed address
- **WHEN** a buyer picks a picture
- **THEN** an address of the purpose of the form is asked for, the file is put there with its type and `If-None-Match: *`, and its key is kept
- **VERIFIED BY**: `apps/buyer/src/lib/upload/pictures.test.ts` `puts the file with its type and If-None-Match and answers the key`, `apps/buyer/src/lib/upload/actions.test.ts` `asks for an address of %s`

#### Scenario: Buyer pictures: Progress, retry and removal
- **WHEN** an upload runs, fails, or a picture is removed
- **THEN** the percent is shown, "Thử lại" uploads it again and a removed picture sends no key
- **VERIFIED BY**: `apps/buyer/src/lib/upload/pictures.test.ts` `reports the percent sent`, `apps/buyer/src/components/PictureField.test.tsx` `offers a retry after a failed upload`, `uploads, reports the keys and drops a removed picture`

#### Scenario: Buyer pictures: A refused address says why
- **WHEN** `CreatePictureUpload` refuses the picture
- **THEN** the field shows the words of the refusal and nothing is put into the store
- **VERIFIED BY**: `apps/buyer/src/components/PictureField.test.tsx` `shows the words of a refused grant`, `apps/buyer/src/lib/upload/pictures.test.ts` `gives the words of a refused grant and puts nothing`, `apps/buyer/src/components/PictureField.test.tsx` `drops the words of a refused grant with the removed picture`

#### Scenario: Buyer pictures: A review sends its keys
- **WHEN** a buyer sends a review with a picture, or while a picture is still uploading or has failed
- **THEN** the review carries the key, and otherwise nothing is sent
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `sends the keys of the uploaded pictures`, `does not send while a picture is still uploading`, `apps/buyer/src/features/review/ReviewModal.test.tsx` `does not send while a picture has failed to upload`

#### Scenario: Buyer pictures: A dispute sends its code and evidence
- **WHEN** a buyer sends a dispute with a code and a picture, or while a picture is still uploading or has failed
- **THEN** the dispute carries the code and the key, and otherwise nothing is sent
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `sends a code without a note and the keys of the evidence`, `does not send while evidence is still uploading`, `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `does not send while a picture has failed to upload`

### Requirement: Pictures are shown to the people who may see them

The product page SHALL show the pictures of a review by the addresses of `media_links`, and the dispute of the buyer SHALL show the reason of its code and the evidence by the signed addresses of `evidence_links`.

#### Scenario: Buyer pictures: A review shows the links of the store
- **WHEN** a review with keys and links is read
- **THEN** the pictures have the links, and a key without a link draws nothing
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/reviews.test.ts` `shows the links of the store and not the keys`

#### Scenario: Buyer pictures: A dispute shows its reason and evidence
- **WHEN** the buyer reads a dispute with a code and evidence
- **THEN** the entry names the reason and shows each picture with a link to it
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/disputes.test.ts` `reads the reason code and the evidence links of a dispute`, `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `shows the reason of the code and the pictures of the evidence`

### Requirement: The browser may reach the store

The policy of the buyer app SHALL allow the public origin of the store for `connect-src` and `img-src` in compose, dev and staging, and the store SHALL answer the cross-origin upload of the app.

#### Scenario: Buyer pictures: The store is in the policy and answers the app
- **WHEN** the policy and the settings of compose, dev and staging are read
- **THEN** the store of engagement is the origin that the policy allows, and no setting narrows the origins that the store answers, and the check fails for one that does
- **VERIFIED BY**: `apps/buyer/next.config.test.ts` `is allowed for uploads and pictures in %s`, `infra/gitops/tests/test_stores_chart.py` `test_browsers_upload_to_the_store_that_the_buyer_app_allows`

### Requirement: The other forms of the buyer follow the backend

The forms and pages of the buyer app SHALL take limits from `FIELD_LIMITS`, amounts and ages from the services, and SHALL report a failed action beside its control.

#### Scenario: Buyer forms: The address form checks name, street and phone
- **WHEN** a buyer saves an address
- **THEN** a name over 80 characters, a street over 200 or a number that is not a mobile number is refused in the form and in the action
- **VERIFIED BY**: `apps/buyer/src/features/address/domain/validation.test.ts` `takes mobile numbers only`, `apps/buyer/src/features/address/domain/validation.test.ts` `limits the name to 80 and the street to 200 characters`

#### Scenario: Buyer forms: Questions, answers and collection names stop at their limits
- **WHEN** a buyer types a question, an answer or a collection name
- **THEN** the box holds no more than the limit of `FIELD_LIMITS`, and questions and answers show a counter
- **VERIFIED BY**: `apps/buyer/src/features/formLimits.test.tsx` `address name and street`, `apps/buyer/src/features/formLimits.test.tsx` `collection name, in both forms`, `apps/buyer/src/features/formLimits.test.tsx` `question and answer are counted`

#### Scenario: Buyer forms: A saved search keeps its filters
- **WHEN** a buyer saves a search with filters and opens it again
- **THEN** the filters are sent under the keys of the search service and the link applies them
- **VERIFIED BY**: `apps/buyer/src/features/search/domain/savedFilters.test.ts` `are kept under the keys of the search service`, `apps/buyer/src/features/search/domain/savedFilters.test.ts` `come back when the saved search is opened`, `apps/buyer/src/app/(shop)/search/page.test.tsx` `gives the panel the filters of the URL`, `apps/buyer/src/features/search/SavedSearches.test.tsx` `saves the filters and links the saved row with them`

#### Scenario: Buyer forms: Saved searches of one keyword are told apart
- **WHEN** two saved searches have one keyword and different filters
- **THEN** each row shows its filters and the names of the rows and of their delete buttons differ, also when two filters read the same
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `tells apart the rows and delete buttons of one keyword by their filters`

#### Scenario: Buyer forms: Search is filtered by brand
- **WHEN** the search answers a brand facet
- **THEN** each brand is offered by its name and the chosen one is a removable filter
- **VERIFIED BY**: `apps/buyer/src/features/search/brandFilter.test.tsx` `offers the brands of the facet by their names`, `apps/buyer/src/features/search/brandFilter.test.tsx` `shows the chosen brand as a removable filter`, `apps/buyer/src/features/search/SearchBlocks.test.tsx` `names the chosen brand in the active filters`

#### Scenario: Buyer forms: The product page lists brand, origin and weight
- **WHEN** a listing carries a brand, an origin or a weight
- **THEN** the specs name them, and a value the seller did not give has no row
- **VERIFIED BY**: `apps/buyer/src/features/listing/attributes.test.tsx` `lists brand, origin and weight`, `apps/buyer/src/features/listing/attributes.test.tsx` `omits what the seller did not give`

#### Scenario: Buyer forms: Shipping amounts come from the order service
- **WHEN** the product page states shipping
- **THEN** the range and the free-shipping threshold are the ones `CalculateShippingFee` answers, and without an answer no amount is named
- **VERIFIED BY**: `apps/buyer/src/features/listing/shippingRule.test.tsx` `shows the range and threshold of the quote`, `apps/buyer/src/features/listing/shippingRule.test.tsx` `names no amount without a quote`

#### Scenario: Buyer forms: The age limit of a referral code comes from the service
- **WHEN** a buyer reads the redeem form
- **THEN** the number of days is `redeem_max_account_age_seconds`, and without it no number is named
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/redeemAge.test.tsx` `states the days of the service`, `apps/buyer/src/features/account/referral/redeemAge.test.tsx` `states no number when the service gave none`

#### Scenario: Buyer forms: A cart line whose variant is gone is marked
- **WHEN** order refuses a checkout with `VARIANT_REQUIRED` or `VARIANT_UNKNOWN`
- **THEN** the buyer is led to the cart, where the line named by `cart_item_id` is marked
- **VERIFIED BY**: `apps/buyer/src/features/cart/goneVariant.test.tsx` `is named by the refusal of order`, `apps/buyer/src/features/cart/goneVariant.test.tsx` `is marked in the cart`

#### Scenario: Buyer forms: An error is a message in place
- **WHEN** an action of the buyer fails
- **THEN** the message is shown beside the control and no error toast is raised
- **VERIFIED BY**: `apps/buyer/src/app/noErrorToast.test.ts` `are messages in place, never error toasts`, `apps/buyer/src/features/order/CancelDialog.test.tsx` `says in the dialog that no answer came when the cancel throws`, `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `says in place that no answer came when the action throws`

#### Scenario: Buyer forms: A redirect of an action is not shown as a failure
- **WHEN** a server action of an app ends in a redirect or a not-found and the form that called it catches what it throws
- **THEN** the form lets the control error of Next pass and shows no message of a failure
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `lets a redirect of the action pass without a message`, `packages/web/contract/src/views/server-action-catches.test.ts` `lets the control errors of Next pass`

#### Scenario: Buyer forms: Cancel order and delete account confirm in a dialog
- **WHEN** a buyer cancels an order or asks for deletion
- **THEN** `ConfirmDialog` keeps the choice, shows the refusal and cannot be confirmed before the quote or the password
- **VERIFIED BY**: `apps/buyer/src/features/order/CancelDialog.test.tsx` `shows a refused cancel in the dialog and asks the quote again`, `apps/buyer/src/features/privacy/DeleteAccountModal.test.tsx` `PV18 confirm is disabled for an empty password`

#### Scenario: Buyer pictures: An uploaded review picture is shown from the store
- **WHEN** a buyer sends a review with a real picture on the stack
- **THEN** the store takes the upload and the product page loads the picture
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/review_integrity_ui.feature` `A review is sent with a picture that is uploaded to the store`
