## Why

- The seller copilot picks the suggested reply by substrings without accents: "tính năng" gets the reply on height and weight, "có sản phẩm" the one on stock, "giá size L" the one on wholesale price.
- A new share link stores a preview title, description and image URL that name a real brand and its image host. No app renders them.

## What Changes

- One function returns a `CopilotIntent` from whole phrases of the buyer message. The stock claim check of a draft matches whole phrases in the same way.
- A new share link stores an empty preview title, description and image URL.

## Capabilities

### Modified Capabilities
- `ai-copilot-grounding`, `sharing-service`

## Impact

`contexts/ai/ai` and `contexts/growth/referral`. No contract, SQL migration, event or configuration change. Links that exist keep their stored preview.

## Non-goals

- No new intent, no new reply text and no model that classifies the message.
- No preview on the pages of the apps beyond what they render today.

## Non-functional requirements

- The classification stays in process, with no extra call.
- Creating a share link does the same store calls as before.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The buyer message is untrusted text. It only selects one of the fixed reply sets and is never copied into a mock draft.
- A draft of the model that claims stock is still refused when the listing has none.
- An empty preview removes a third party image URL from the answers of `ResolveShareLink`.
