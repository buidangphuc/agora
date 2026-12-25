## Why

Magic Listing suggests a fixed price for a word in the title: every "tai nghe" costs 250,000 to 490,000 VND, whatever the
marketplace sells. Sellers read an invented number as advice.

## What Changes

- The suggested price is the 25th to 75th percentile of the prices of similar published listings of other sellers. The answer
  says how many listings it comes from (`comparable_count`).
- With fewer than 5 prices there is no suggestion, and the form says so.
- The fixed price table is deleted.
- `model_version` of `MagicListing` becomes `rules-v2`, so the accept rates of both can be compared.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `ai-assistant`: the price comes from comparable listings.
- `ai-copilot-grounding`: the model version of `MagicListing`.
- `ui-seller`: the card names the source of the price or says that there is none.

## Impact

`contracts/platform/ai/v1/ai.proto` (one new field), `contexts/ai/ai`, `apps/seller`. `ai` already calls `search` and `listing`
for the assistant; no new call direction, setting or scope.

## Non-goals

Sold prices; similar listings by meaning; a model for the title or the description.

## Non-functional requirements

- One search of at most 40 results and one batch read per call.
- The call waits at most `ASSISTANT_SEARCH_TIMEOUT_SECONDS` + `ASSISTANT_LISTING_TIMEOUT_SECONDS` (1.3 s by default) for them.

## Data classification

No new data is stored. Prices, titles and seller ids of published listings are public. Logs hold no title and no seller id.

## Threat model

A seller could publish listings to move the price that others see. At most 2 listings per seller count, 5 are needed, and the
percentiles ignore extreme prices. The seller id comes from the authenticated principal, never from the request.
