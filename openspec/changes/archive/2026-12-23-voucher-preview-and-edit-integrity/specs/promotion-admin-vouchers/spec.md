## ADDED Requirements

### Requirement: A voucher update is all or nothing

`UpdateVoucher` SHALL write `ends_at`, `quota`, `per_user_limit` and `new_user_only` in one conditional UPDATE. When any condition or constraint refuses the write, none of the fields SHALL change.

#### Scenario: A failed update of several fields changes none
- **WHEN** an admin sends a valid `ends_at` and `quota` together with a `per_user_limit` that the database refuses
- **THEN** the call fails and `ends_at`, `quota` and `per_user_limit` are unchanged; the same request with an accepted limit changes all three
- **VERIFIED BY**: team-promotion `internal/voucher` `TestUpdateVoucherChangesAllFieldsOrNone`

#### Scenario: Per-user rules refused by kind leave the quota unchanged
- **WHEN** the store receives a valid quota with a per-user change for a VOUCHER_KIND_NEW_USER voucher
- **THEN** it refuses the write and neither field changes
- **VERIFIED BY**: team-promotion `internal/store` `TestPostgresVoucherUpdateRefusedByKindChangesNothing`
