## ADDED Requirements

### Requirement: The gateway forwards only listed metadata of a refusal

The gateway SHALL drop the metadata of every upstream `ErrorInfo`, except the keys on an explicit list of domain, reason and key, and only when the upstream code is `FAILED_PRECONDITION`. The list SHALL hold `order` / `FLASH_BUYER_LIMIT` / `allowed` and nothing else.

#### Scenario: Flash buyer limit: The allowed number reaches the browser
- **WHEN** `order` refuses a checkout with `FAILED_PRECONDITION`, reason `FLASH_BUYER_LIMIT` and the metadata `allowed` = `2`
- **THEN** the client gets domain, reason and `allowed` = `2`
- **VERIFIED BY**: `edge/gateway/internal/edge/error_info_forward_test.go` `TestTheAllowedNumberOfTheFlashLimitReachesTheClient`

#### Scenario: Flash buyer limit: Unlisted metadata is dropped
- **WHEN** an upstream sends another key with that reason, the key `allowed` with another reason or another domain, or the listed one with another code such as `UNAVAILABLE`
- **THEN** the client gets domain and reason without that metadata
- **VERIFIED BY**: `edge/gateway/internal/edge/error_info_forward_test.go` `TestUnlistedMetadataOfARefusalIsDropped`
