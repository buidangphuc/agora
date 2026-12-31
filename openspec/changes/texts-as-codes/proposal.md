## Why

- Plan bullets, quick replies, the text of erased chats and reviews and the names of people without one are sentences that a Go service builds, so an app cannot write them in another way.

## What Changes

- `ListPlans` sends the limits of each plan; the apps write the bullets. **BREAKING**: `Plan.features` is removed.
- `ListQuickReplies` sends codes. **BREAKING**: `quick_replies` is removed.
- An erased chat message and thread preview are marked by flags and stored empty; an erased review author by `author_erased`.
- A review or message of a user without a name stores no name.
- Migration `chat/0002_erased_flags`. `subscription_plans.features` stays unread and is dropped one release later.

## Capabilities

### Modified Capabilities
- `chat-user-erasure`, `engagement-user-erasure`, `user-display-name`, `chat-service`, `typed-app-values`, `seller-plan-ui`

## Impact

`contracts`, `chat`, `engagement`, `promotion`, `packages/web/contract` and the three apps; `gateway` only needs a build with the new contract. All go out in one release.

## Non-goals

- The notices (change `notices-as-codes`), the quick replies of the AI copilot and the texts of orders and payments.

## Non-functional requirements

- No new call, dependency or setting. Both new columns have defaults, so the previous version runs on the migrated database.

## Data classification

No new data is collected. The erasure stores less: empty strings in place of placeholder sentences.

## Threat model

- No new RPC, caller or permission. The flags are set by the services from their own rows; a client cannot set them.
- A quick reply code that a build does not know is left out, never shown.
