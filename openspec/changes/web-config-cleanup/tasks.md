## 1. Tests first

- [ ] 1.1 Red tests: UTF-8 name, settings table, seller terms version, suggest route, shared files, template image and gap G1

## 2. Implementation

- [ ] 2.1 Decode the token as UTF-8
- [ ] 2.2 Remove `serviceName` with `OTEL_SERVICE_NAME`, and the flag variant code with `FLAG_ENTITY_SALT`
- [ ] 2.3 Compose build arguments and the settings tables of the READMEs
- [ ] 2.4 Seller terms constant and the version of the legal page
- [ ] 2.5 Remove `/api/listings`; 502 from `/api/suggest`
- [ ] 2.6 Share the identical files in `packages/web`
- [ ] 2.7 Template images, and remove row G1

## 3. Verification

- [ ] 3.1 Vitest of the touched files, `tsc`, lint and boundary checks of the three apps and `packages/web`
- [ ] 3.2 Build of the buyer and the seller app with other URLs: the canonical link and the buyer link show them
