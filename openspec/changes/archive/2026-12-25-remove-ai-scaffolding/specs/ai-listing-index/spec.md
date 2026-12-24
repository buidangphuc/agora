## REMOVED Requirements

### Requirement: The listing indexer keeps only PUBLISHED listings retrievable

**Reason**: the listing indexer and its RAG store are removed. No product path read that store.

**Migration**: none. `search` indexes listings and hides the ones that are not published.
