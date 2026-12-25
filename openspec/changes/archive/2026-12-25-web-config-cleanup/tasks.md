## 1. Tests first

- [x] 1.1 Red tests: UTF-8 name, settings table, seller terms version, suggest route, shared files, template image and gap G1

## 2. Implementation

- [x] 2.1 Decode the token as UTF-8
- [x] 2.2 Remove `serviceName` with `OTEL_SERVICE_NAME`, and the flag variant code with `FLAG_ENTITY_SALT`
- [x] 2.3 Compose build arguments and the settings tables of the READMEs
- [x] 2.4 Seller terms constant and the version of the legal page
- [x] 2.5 Remove `/api/listings`; 502 from `/api/suggest`
- [x] 2.6 Share the identical files in `packages/web`
- [x] 2.7 Template images, and remove row G1

## 3. Verification

- [x] 3.1 Vitest of the touched files, `tsc`, lint and boundary checks of the three apps and `packages/web`
- [x] 3.2 Build of the buyer and the seller app with other URLs: the canonical link and the buyer link show them
