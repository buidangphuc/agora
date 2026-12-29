## ADDED Requirements

### Requirement: The mark of the old import is gone

Migration `0005` of `listing` SHALL drop the column `shops_copy.featured_set` and SHALL change nothing else. The release before SHALL run on the new schema, because it does not write the column.

#### Scenario: Old mark: Dropped
- **WHEN** a database at `0004` holds shop copies and featured products and migration `0005` runs
- **THEN** the column is gone, no row is missing or changed, and featured products are set and read as before
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/featured_mark_dropped_pg_test.go` `TestTheFeaturedMarkIsDropped`
