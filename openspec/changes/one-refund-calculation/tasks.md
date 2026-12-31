## 1. Package

- [ ] 1.1 Red: golden vectors in `contracts/testdata/undo-vectors.json` and a table test that reads them (unit)
- [ ] 1.2 Red: property test over random orders: every part closes exactly, no part is negative, no cap is passed (unit)
- [ ] 1.3 `packages/go/pkg/undocalc`

## 2. payment

- [ ] 2.1 Red: a partial refund returns the share rounded down; the same partial refund takes the same voucher share online and by cash on delivery (unit)
- [ ] 2.2 `RefundedPart` on `undocalc.Share`; `ReversalTarget` and `ClawbackTarget` go; the reconciliation uses the same function
- [ ] 2.3 Store tests with a real database: `make check UNIT=payment`

## 3. order

- [ ] 3.1 `cod_return.go` and its fake use `undocalc`; `refundsplit` is deleted (unit)
- [ ] 3.2 Store tests with a real database: `make check UNIT=order`

## 4. Docs

- [ ] 4.1 `FEATURES.yaml` entries, README of `payment`, `packages/go`
