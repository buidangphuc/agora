## Why

A scan for free text that stands for a fixed set found values that `ai`, `analytics`, `listing` and the buyer app read differently from
the side that writes them:

- Magic Listing took the chosen category id for its name, printed `cat-electronics` in the draft, and suggested ids that `listing` does not have.
- Keywords were compared as parts of words. "Tai nghe cao cấp" was fashion, "Giao hàng chậm" was a complaint about the price, and
  "dịch vụ khi mua" sent a listing to review as "vũ khí".
- The assistant kept the letter đ when it removed accents, so "đổi trả" and "đẹp" matched nothing.
- Buyers saw the English code of the review sentiment.
- `analytics` compared the whole model version with one word, so the fallback share was 0% during an outage.
- An experiment setting with an unknown name was ignored, and the variant was reported as if it ran.
- `promote` made an official tag of any misspelled slug, and `explore` offered official tags again.
- `ga4_events` kept `favorite`, which GA4 knows as `add_to_wishlist`.

## What Changes

- `ai` selects the title of Magic Listing by category id, shows the Vietnamese name, and leaves an unknown category empty. It suggests a
  price only for a keyword of the category.
- One function removes accents in `ai`, the letter đ included. Reviews, titles and follow-up questions are read by whole words, with accents
  when the text has them.
- New enum `ReviewSentiment` in `ai.proto`, sent in `SummarizeReviewsResponse.review_sentiment`. The string `sentiment` is deprecated and
  empty. The buyer app shows a Vietnamese label.
- `analytics` reads the tier of the model version. `popular` and `serving-fallback` count as fallback.
- An unknown ranking model or guard feature rejects the attachment: the arm is `unassigned` and a warning is logged.
- `promote` answers 422 for an unknown slug and 409 for a duplicate of an official tag. `explore` skips such duplicates.
- The prohibited-term list of `listing` matches whole words with their accents, across spaces and punctuation.
- `ga4_events` and the GA4 reconciliation take their names from one map.
- Three lists live once in `contracts/testdata` and are read by tests of each side: `categories.json`, `recommendation-tiers.json` and
  `ga4-event-names.json`.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `ai-assistant`, `ai-assistant-arms`, `ui-product-detail`, `recs-experiment-arms`, `recsys-online-evaluation`, `tag-taxonomy-enrichment`,
  `listing-status-ownership`, `ga4-destination`

## Impact

`ai`, `analytics`, `listing`, `apps/buyer`, `contracts`; a test only in `packages/web`. No migration and no configuration change. The view
`ga4_events` is replaced when the consumer opens the warehouse.

## Non-goals

- The colour and size tags of the taxonomy.
- The name of the request field `category_hint`, which holds an id.
- Own fields for tier, ranker and arm in the recommendation response and the tracking event.
- `ASSISTANT_GUARD_CONFIG`, which still accepts an unknown feature.

## Non-functional requirements

- The screen compares each term with each position of the text once, without a request or a regular expression.
- The other changes compare strings in memory and add no request, query or lock.

## Data classification

No new data is collected, stored, logged or sent. The new warning names the flag and no user.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| The prohibited-term screen | A seller hides a term with spaces, hyphens or the other tone placement | They are ignored; tests cover each |
| The prohibited-term screen | A seller drops some accents of a term, for example "thuốc la" | Not matched by the list any more, because "siêu chất cam kết" would match "chất cấm"; the AI screen still reads the text, but its default mock only knows a marker |
| The tag taxonomy | A typing error of an admin creates a public filter | The request is refused as a whole; the route keeps the scope `admin` |
| Experiment reports | A variant is counted although its setting did not run | The arm is `unassigned` |

## Rollout and rollback

`ai` ships before the buyer app. In the other order the card has no sentiment label until `ai` follows. A rollback of one of them has the
same effect.
