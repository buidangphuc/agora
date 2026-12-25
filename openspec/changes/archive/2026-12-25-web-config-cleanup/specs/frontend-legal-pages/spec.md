## ADDED Requirements

### Requirement: The seller terms version is one value in the app, in identity and on the page

The seller app SHALL hold the seller terms version as a constant and SHALL read no setting for it. The constant SHALL equal the first entry of
`SELLER_TERMS_VERSIONS` of `identity` in compose and in GitOps, and the `version` of `content/legal/dieu-khoan-nguoi-ban.md`.

#### Scenario: The four places hold the same seller terms version
- **WHEN** the unit suite reads the constant, the compose file, the GitOps values of `identity` and the legal page
- **THEN** all four hold the same version, else the test fails
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/onboardingTerms.test.ts` `the constant equals the version of compose, GitOps and the legal page`
