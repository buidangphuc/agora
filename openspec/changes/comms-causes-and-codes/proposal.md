## Why

Rules that a user can hit in `chat`, `notification`, `shop`, `logistics`, `eval` and `ai` are refused with English text only, so no app can say the cause. Suspensions and AI rejections are free text, two shop texts are not screened, and codes that only Go checks have no CHECK.

initiative: ui-system (wave R1, BE-COMMS)

## What Changes

- An ErrorInfo reason per rule, with limits and the wrong field as metadata.
- Reason codes for a shop suspension and for the rejection of an AI answer.
- Shop name and tagline are screened; a chat payload is refused; the assistant bounds its question and history.
- CHECKs for the codes, and a contract test over all Go services.

## Capabilities

### New Capabilities

- `refusal-contract`

### Modified Capabilities

- `shop-core`, `chat-service`, `logistics-parcels`, `notification-contract`, `eval-service-ops`, `eval-covert`, `eval-proto`, `ai-assistant`.

## Impact

`contexts/shop`, `contexts/logistics`, `contexts/messaging`, `contexts/ai`, `contracts`. The admin app has to send the reason codes (ADMIN-DECISIONS) and the apps have to show the words (WORDS) in the same pull request.

## Non-goals

- Words and screens in the apps. A limit constant that the web can read: no pattern for it exists in the contract.

## Non-functional requirements

- A reason adds no call and no query. The screening is an in-process check of at most 120 characters.
- Migrations clean the rows before they add a CHECK, so they run on the dev data.

## Data classification

personal data: chat content and suspension notes, as today. No new field holds personal data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Buyers of a shop | Spoofing: contact details in a shop name or tagline lead a sale off the platform | Both are screened in the service |
| A refusal | Information disclosure: metadata tells more than the message | Metadata holds only limits and field names, never input |
| The note of staff about a shop | Information disclosure: the seller reads what a complainant or the police said | The note is set only for `shop.view`; the owner reads the code |
| A suspension | Repudiation: staff suspend without a stated cause | A code is required and written to the audit log before the change |
| The chat store | Tampering: unchecked JSON reaches a reader | A payload is refused |

## Rollout and rollback

Released once with the apps of the same pull request. No production, no real data; a fault is fixed forward.
