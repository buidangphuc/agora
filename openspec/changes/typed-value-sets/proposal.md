## Why

Several values with a fixed set still travel as free text. The two sides keep their own copy of the list, and the copies differ: a
seller sees `PLATFORM_VOUCHER_CLAWBACK` and `COMPLETED` in the wallet and `-1` as the limit of the Premium plan, every KYC upload is
stored as `national_id`, a moderator cannot answer a report of a scam with the reason scam, and the voucher `SALE10` is not found when
a buyer types `sale10`.

## What Changes

- **BREAKING** The contract carries each set as an enum or a typed message: plan limits, saga step kind and status, wallet entry type
  and status, moderation reason, screen flag, report reason, KYC document type and reject reason, share target. The text fields are
  deprecated and never read or set.
- One enum `ModerationReason` serves decisions, reports and the AI screen. Decisions gain `SCAM`.
- The services refuse unknown values, store the lower-case name of the value and guard the column with a CHECK.
- Voucher and referral codes are trimmed and in upper case, on write and on every lookup.
- The seller chooses the KYC document type. The three apps show Vietnamese labels from exhaustive maps in the web contract package.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `typed-app-values`: the closed sets, the code spelling, typed plan limits and shared labels.
- `trust-contract`, `trust-legal-contract`: the typed fields.
- `listing-moderation`, `listing-reports`, `listing-plan-cap`, `ai-listing-screen`, `kyc-documents`, `sharing-service`: typed values.
- `admin-moderation-ui`, `admin-kyc-queue-ui`, `seller-kyc-ui`, `seller-listing-status-ui`, `ui-seller`, `ui-orders`: labels.

## Impact

- `contracts/platform/{ai,engagement,listing,order,payment,promotion,sharing,verification}/v1`, the services of growth, payment,
  verification, order, engagement, listing and ai, `packages/web/contract/src/views`, the three apps, the seed scripts.
- Migrations: verification 0003, promotion 0003, payment 0003, referral 0004, engagement 0002.
- The images of the seven services, `gateway` and the three apps are rebuilt together.

## Decisions

- Voucher refusals are not part of this change: `voucher-refusal-codes` has them.
- The deprecated text fields stay in the contract as reserved history, as in `voucher-refusal-codes`; removing them is one later step.
- `SELLER_ENFORCEMENT` cannot be given by an admin. It says that the account was restricted, which only the service knows.
- An unknown text in the wallet ledger fails the call. A wallet that hides or renames a money entry is worse than an error.
- An unknown screen flag is shown as unknown and does not fail the queue.

## Non-goals

- Account status reasons of `identity`, and removal of the deprecated fields.

## Non-functional requirements

- Compatibility: nothing is in production. An old app against a new service shows empty reasons, so all images change together.
- Security: a value outside a set is refused before any write.
- Performance: no new call and no new query.

## Data classification

No new kind of data. The KYC document type was stored before, always as a national id; it now holds what the seller chose. It is shown to
the reviewer only, as before.

## Threat model

- Tampering: a forged number for a reason, a type or a target is refused by the service, whatever the app sends.
- Repudiation: the audit entries of `kyc.review` and `listing.moderate` keep the lower-case name of the reason.
- Information disclosure: the seller reads a generic text for `SUSPECTED_FRAUD`, and screen flags stay for admins only.
