## REMOVED Requirements

### Requirement: Flag variants are evaluated on the server and exposure is reported once

**Reason**: no page of the buyer app evaluates a variant, so `getVariant`, `ExperimentExposure` and `FLAG_ENTITY_SALT` have no user.
**Migration**: "Feature flags are evaluated on the server only" keeps the browser rule. The flag `home-feed-ranker` of `ai` and the event
`experiment_exposure` of `gateway` and `analytics` stay.

## ADDED Requirements

### Requirement: Feature flags are evaluated on the server only

The flag module of the buyer app SHALL be server-only. No client component SHALL reach it or the flag SDK, and no public setting SHALL hold the
address of Flipt.

#### Scenario: A browser bundle never contains the flag client
- **WHEN** the imports of every client component of the buyer app are followed
- **THEN** none reaches `@openfeature/server-sdk` or the flag module, and the flag module reads no `NEXT_PUBLIC_` setting
- **VERIFIED BY**: `apps/buyer/src/lib/flags/index.test.ts` `no client component reaches the flag module or SDK, and the address is not public`
