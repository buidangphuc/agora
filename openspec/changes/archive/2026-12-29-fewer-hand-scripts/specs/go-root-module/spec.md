## REMOVED Requirements

### Requirement: One image recipe builds the migrations of a context

**Reason**: a scenario of it is gone with this change; the rest stays under a new name.

**Migration**: "One recipe builds the migration image of a context".

## ADDED Requirements

### Requirement: One recipe builds the migration image of a context

`infra/docker/migrations.Dockerfile` SHALL build `agora-<context>-migrations` from the runner and the folder named by the build argument `UNIT`
(`contexts/<context>/migrations`), without its `*.down.sql` files, which are for tests only. The image SHALL run as a non-root user, hold nothing else and take the name of the unit as its argument. A change of the
recipe or of the database bootstrap SHALL select every Go unit, and a change of the bootstrap SHALL also run the tests of `packages/go`, which prove its roles.

#### Scenario: The migration image holds the runner and the SQL of one context
- **WHEN** the recipe and its allow-list are read
- **THEN** the final image runs as non-root, starts `/migrate`, and copies only the runner and the folder in `UNIT`; without `UNIT` the build fails
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_migration_image_holds_the_runner_and_the_sql_of_one_context`

#### Scenario: The migration image holds no down file
- **WHEN** the allow-list of the recipe is read
- **THEN** it leaves every `*.down.sql` out of the build
- **VERIFIED BY**: `tools/asdlc/tests/test_root_go_module.py` `test_a_migration_image_leaves_the_down_files_out`

#### Scenario: A changed recipe selects every Go unit
- **WHEN** the recipe, its allow-list or the bootstrap script changes
- **THEN** every Go unit is selected
- **VERIFIED BY**: `tools/asdlc/tests/test_units.py` `test_the_recipe_and_the_roles_of_migrations_select_every_go_unit`
