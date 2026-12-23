# [W0-T1] eval-contract

## Role
feature-run worker (change `openspec/changes/archive/2026-12-23-eval-contract`)

## Objective
Implement OpenSpec change `eval-contract` test-first per its tasks.md (scenario names there); context in plans/llm-eval-platform/00-spec.md, plans/llm-eval-platform/interfaces.md and the change's proposal.md.
- New `platform/eval/v1/eval.proto` (LabelingService, EvalAdminService, FeedbackService; enums Verdict, Audience; Card, BlindTask, ReviewItem, report and run messages; scopes and limits in comments); `identity.proto` gains `AuthResult.must_change_password`, `AccountAdminService.CreateLabeler` and `ConsentLookupService.GetUserConsent`; `audit.proto` catalogue gains `labeler.create` (26 -> 27). Additive, `buf breaking` clean.
- Byte-identical re-vendoring of `identity.proto` and `audit.proto` into every consumer repo the existing consumer-copies tests pin (they run under `go test ./...` in packages/proto), plus the committed fe-platform api-client identity stubs (`proto:check`) and the re-vendored api-client tarballs. The new `eval.proto` is copied into consumers by the slices that consume it (team-eval, team-gateway, team-ai, team-frontend, team-frontend-admin), not here.
- depends_on: none
- base: `feat/llm-eval-platform` (wave 0 runs alone)

## Write-set (EXCLUSIVE)
- platform-core/packages/proto/platform/eval/**
- platform-core/packages/proto/platform/identity/v1/identity.proto
- platform-core/packages/proto/platform/identity/v1/identity_contract_test.go
- platform-core/packages/proto/platform/audit/v1/audit.proto
- platform-core/packages/proto/platform/audit/v1/auditquery_roundtrip_test.go
- platform-core/packages/proto/*_test.go
- platform-core/packages/proto/platform/identity/v1/*_test.go
- platform-core/packages/proto/platform/audit/v1/*_test.go
- platform-core/FEATURES.yaml
- platform-core/README.md
- team-identity/README.md
- team-identity/proto/README.md
- team-*/proto/platform/identity/v1/identity.proto
- team-*/proto/platform/audit/v1/audit.proto
- fe-platform/packages/api-client/src/generated/platform/identity/v1/*
- fe-platform/.changeset/*
- team-frontend/vendor/fe-platform-api-client.tgz
- team-frontend/package-lock.json
- team-frontend-seller/vendor/fe-platform-api-client.tgz
- team-frontend-seller/package-lock.json
- team-frontend-admin/vendor/fe-platform-api-client.tgz
- team-frontend-admin/package-lock.json

## Verify
- `cd platform-core/packages/proto && go vet ./... && go test ./...` (contract tests 1.1/1.2, catalogue test, consumer-copies tests)
- `make -C platform-core check` (buf lint + breaking vs base)
- `make -C platform-core proto`
- `bash platform-core/packages/proto/trust_legal_consumer_copies_test.sh && bash platform-core/packages/proto/q7_consumer_copies_test.sh && bash platform-core/packages/proto/pah_contract_test.sh`
- `cd fe-platform && npm ci && npm run check` (proto:check, vendor:check)
- `openspec validate eval-contract --strict`
- e2e: none (task 2.1: every scenario is descriptor-level, verified by the Go contract tests). Behaviour is covered by eval-labeler-role and eval-labeling-service.
