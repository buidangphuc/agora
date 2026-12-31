## REMOVED Requirements

### Requirement: The ledger store keeps settlement and refund rows unique and sign-consistent

**Reason**: the rows with a type and a sign of their own are gone. A batch of the balanced ledger has one entry for each account and sums to 0, which the database keeps.

**Migration**: `balanced-ledger`, requirements "Every batch of the ledger sums to zero" and "A batch is written once under a natural key". The old rows are not copied; the data of `payment` is reset with the release.
