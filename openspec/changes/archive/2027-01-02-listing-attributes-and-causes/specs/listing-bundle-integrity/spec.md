## ADDED Requirements

### Requirement: A bundle title is limited and screened

`CreateBundle` SHALL store a trimmed title of 1 to 120 characters that the listing screen allows, and SHALL refuse the
call when the screen does not answer. Each refusal of a bundle SHALL carry its own reason.

#### Scenario: A refused bundle names its cause

- **WHEN** a seller creates a bundle with a blank, long or listed title, too few listings, a repeated listing or no discount
- **THEN** the call fails with the reason of that cause and no bundle is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/refusal_causes_test.go` `TestBundleRefusalsNameTheirCause`
