## Why

Deciding on listings, reports and reviews needs the scope `admin`, so a moderation team cannot exist without every other right. Step P4 of `plans/core-entities/staff.md`.

## What Changes

- Six staff permissions in the new area `moderation`: `moderation.view`, `moderation.decide`, `report.view`, `report.decide`, `review.view`, `review.hide`. Each of the three that act needs its `view`. None is sensitive.
- `listing`, `engagement` and the gateway ask for them instead of `admin`.
- **BREAKING** An admin can no longer edit or delete the listing of a seller. `UpdateListing` and `DeleteListing` know only the owner of the listing. Staff take a listing down with `ModerateListing`.
- Admin app: one listing queue at `/admin/listings`, reports at the new page `/admin/reports`. `/admin/cases` keeps disputes and referral rewards for the owner; the old tabs redirect.
- Seller app: the edit page and the order page know only the owner of the listing and the seller of the order.
- Migration `0005` of `listing` drops `shops_copy.featured_set`, which nobody writes since `storefront-table-drop`.
- `buf breaking` is closed again for the RPCs of `listing.proto` and the RPCs and messages of `shop.proto` that `storefront-removal` opened.

## Capabilities

### New Capabilities
- `moderation-staff-access`: who of the staff reads and decides on listings, reports and reviews

### Modified Capabilities
- `listing-admin-audit`: the audited edit and delete of an admin go
- `audit-query-contract`: the two actions of that edit and delete leave the catalogue
- `listing-status-ownership`, `listing-stock-edits`, `listing-moderation`, `listing-reports`, `report-resolution`, `review-moderation`, `admin-moderation-ui`, `admin-area-navigation`, `edge-route-policy`, `edge-report-routes`, `trust-contract`, `listing-shop-link` and each other present requirement that names `admin` for these calls, as far as its text changes

## Impact

Contract: comments of the RPCs and the permission catalogue; no message changes. The audit actions `listing.admin_update` and `listing.admin_delete` leave the audit catalogue, because no service writes them any more; an old entry shows its raw name.
Release: only after `storefront-table-drop` was released alone and is healthy. Then `audit` and `identity`, then `catalog community edge admin seller`; the owner signs in again after `identity`.
Archive `storefront-removal`, `storefront-table-drop`, `finance-rights`, `kyc-user-rights`, `shop-rules`, `review-unhide`, `review-seller-reply` and `typed-value-sets` before this change.

## Non-goals

- Disputes: step P7. Referral rewards, review items of the AI quality team and the end of `/admin/cases`: step P8.
- Reports on something else than a listing.
- A search over all reviews.

## Non-functional requirements

- No new query. The listing page makes one call less for a member without `eval.admin`.
- Every decision is audited first and fails closed, as today.

## Data classification

Personal: the id of the reporter and the note of a report, shown to `report.view`; the text of a hidden review, shown to `review.view`. Internal: screen flags and moderation notes, shown to `moderation.view`. No new data is stored, and nothing new is logged.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Listings not on sale | Information disclosure: a member of another team reads drafts, notes and flags | `moderation.view` in `GetListing`, `BatchGetListings`, `ListListings` and the queue |
| Listings of sellers | Tampering: staff change price or stock of a seller | The admin branch of `UpdateListing` and `DeleteListing` is removed |
| Decisions | Repudiation: a staff decision without a trace after the rename | A table test: each permission that acts writes its audit entry first |
| Reporter | Information disclosure to a seller or another team | `report.view` at the edge and in the service |
| Rights | Elevation: a permission name in the token of a service | Staff permissions count only for a principal of type user |
