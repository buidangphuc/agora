## REMOVED Requirements

### Requirement: ai search fills the same attribution fields

**Reason**: `ai` no longer serves `platform.search.v1.SearchService`. No unit called it there.

**Migration**: none. `search` serves the RPC and sets both fields.
