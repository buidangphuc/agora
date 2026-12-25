## ADDED Requirements

### Requirement: Review text holds no contact details and no banned word
`CreateReview` SHALL refuse a comment that holds a Vietnamese phone number, also one written with spaces, dots or hyphens, a link, an email address or a word of the list `internal/textcheck/words.txt`, with `InvalidArgument` and the reason `REVIEW_TEXT_REFUSED` of the domain `engagement`. Words SHALL match whole and with their accents, in any case. The check SHALL run before the order is asked for, SHALL store nothing and SHALL NOT log the text. Reviews stored before are not checked again.

#### Scenario: Contact details and banned words are refused
- **WHEN** a text holds a phone number that is plain, spaced, dotted or with +84, a link, an email address or a listed word
- **THEN** the check refuses it
- **VERIFIED BY**: `contexts/community/engagement/internal/textcheck/textcheck_test.go` `TestRefusedTexts`

#### Scenario: Prices, sizes, dates and order numbers are accepted
- **WHEN** a text holds a price, a list of sizes, a date with a time, an order number or a word that differs from a listed one by an accent or is a part of another word
- **THEN** the check accepts it
- **VERIFIED BY**: `contexts/community/engagement/internal/textcheck/textcheck_test.go` `TestAcceptedTexts`

#### Scenario: A review with a phone number is refused
- **WHEN** a buyer with a completed order sends a comment with a phone number
- **THEN** the call returns `InvalidArgument` with the reason `REVIEW_TEXT_REFUSED`, no review is stored, `order` is not asked and the comment is in no log line
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_text_test.go` `TestReviewWithAPhoneNumberIsRefused`

### Requirement: A posted review cannot be changed by its buyer
No RPC SHALL change the rating, the comment or the photos of a stored review. A second review for the same order and listing SHALL be refused, as today.

#### Scenario: No RPC edits a review
- **WHEN** the methods of `EngagementService` are listed
- **THEN** none updates, edits or deletes a review, and a second CreateReview for the same order returns `AlreadyExists` and leaves the first one as it was
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_text_test.go` `TestNoCallChangesAPostedReview`

#### Scenario: A second review is an error
- **WHEN** a buyer sends another rating for the same order and listing
- **THEN** the call is refused with `AlreadyExists`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_text_test.go` `TestNoCallChangesAPostedReview`
