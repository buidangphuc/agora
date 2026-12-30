## Why

A review is shown to every buyer, and nothing checks its text. A phone number, a link or an insult in it stays on the product page until an admin hides the review. Nothing says either that a review is final.

## What Changes

- `CreateReview` refuses a comment with a phone number, a link, an email address or a word of a short list, with the stable reason `REVIEW_TEXT_REFUSED`.
- The review dialog explains the refusal and says before sending that a review cannot be changed.
- The rule that a posted review cannot be edited is written down and tested.

## Capabilities

### Modified Capabilities
- `review-integrity`: the text check and the rule of the final review.
- `review-ui`: the two texts of the dialog.

## Impact

`contexts/community/engagement`, `apps/buyer/src/features/review`. No contract, table or event changes.

## Decisions

- Refuse at once with a reason. There is no approval queue, because nobody would work through it.
- One reason for all four kinds. The text of the app names them all.
- An order number of ten digits is accepted when letters come directly before it, except after a contact word such as `zalo`.
- `.shop`, `.top` and the like count as a link only with a path: "đẹp.Shop giao nhanh" is a missing space.

## Non-goals

- Product questions and answers, and reviews stored before this change.
- Photo links of a review, which are links by design.

## Non-functional requirements

- Performance: the check is a scan of one text in memory. It runs before the call to `order`.
- Operability: a new word needs a new image of `engagement`.

## Data classification

No new data is collected or stored. The refused text can hold personal data and is not logged.

## Threat model

- Spoofing and fraud: contact details lead a buyer out of the platform. The check raises the effort and does not stop every spelling.
- Denial of service: the patterns run in linear time (RE2).
