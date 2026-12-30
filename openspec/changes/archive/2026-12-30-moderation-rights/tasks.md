## 1. Contract and e2e first

- [x] 1.1 Six permissions in the catalogue, comments of the RPCs
- [x] 1.2 `admin/moderation_team.feature`; `seller/listing_admin_audit.feature` follows the new rule

## 2. Services and gateway

- [x] 2.1 Red, then code: `listing` asks for `moderation.view` and `moderation.decide`
- [x] 2.2 Red, then code: `listing` without the admin edit and delete
- [x] 2.3 Red, then code: `engagement`
- [x] 2.4 Red, then code: gateway policy

## 3. Apps

- [x] 3.1 Red, then code: areas, `/admin/listings`, `/admin/reports`, `/admin/reviews`, redirects of the old tabs
- [x] 3.2 Red, then code: labels and group form
- [x] 3.3 Red, then code: seller app without the admin branches

## 4. Common

- [x] 4.1 Migration `0005` drops `shops_copy.featured_set`; the exceptions of `storefront-removal` leave `contracts/buf.yaml`
- [x] 4.2 Present requirements that name `admin`, READMEs, `FEATURES.yaml`, `.claude/agents/auth-scope-reviewer.md`
- [x] 4.3 e2e on dev
