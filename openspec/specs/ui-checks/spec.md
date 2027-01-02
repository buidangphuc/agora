# ui-checks Specification

## Purpose
Defines the automated checks that keep the four apps on the shared components, tokens and spelling.

## Requirements

### Requirement: The web check refuses a copy of a shared part

The check of each app SHALL fail on a copy of a shared part and MUST name the file, the line and the rule.

#### Scenario: Ui checks: A raw palette class
- **WHEN** a class names a palette colour and not a semantic token
- **THEN** the check fails with the rule `raw-palette`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: A raw control
- **WHEN** a screen draws its own `textarea` or `select`
- **THEN** the check fails with the rule `raw-control`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: The confirm of the browser
- **WHEN** a screen calls `window.confirm` or `confirm` with a text
- **THEN** the check fails with the rule `browser-confirm`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: A hand-made title
- **WHEN** a screen draws an `h1` and the exception list does not name it
- **THEN** the check fails with the rule `hand-made-h1`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: A second money formatter
- **WHEN** a screen formats money or xu by itself
- **THEN** the check fails with the rule `second-money-formatter`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: A direct next/link
- **WHEN** an app imports `next/link`
- **THEN** the check fails with the rule `direct-next-link`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: The other spelling
- **WHEN** a text reads "Huỷ"
- **THEN** the check fails with the rule `other-spelling`
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `%s refuses %s`

#### Scenario: Ui checks: An exception has a cause
- **WHEN** a file is in the exception list
- **THEN** only its named rule is dropped, and an entry that nothing uses fails
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `gives each exception a cause and drops the excepted rule only`, `keeps no exception that nothing uses`

#### Scenario: Ui checks: The apps run the check
- **WHEN** `npm run check` of an app runs
- **THEN** `fe-checks ui` runs and the tree has no violation
- **VERIFIED BY**: `packages/web/checks/src/ui.test.mjs` `is part of the check of each app`, `the apps and the shared packages pass`
