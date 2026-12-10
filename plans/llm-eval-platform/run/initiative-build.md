# initiative-build — llm-eval-platform

integration: worktree /Users/phuc.buidang/Documents/agora-evals, branch feat/llm-eval-platform (base feat/langfuse-llm-observability, PR #133 open)
slice worktrees: /Users/phuc.buidang/Documents/agora-evals-<slice>, branch asdlc/<slice> (human decision 2026-12-10)
execution: one Workflow per wave (human decision 2026-12-10); heavy commands via ~/.cache/agora-env/buildlock.sh
e2e: per-slice step checks collection/red only; real e2e runs once per wave on the integration branch (single feature env), then at converge

| wave | slices | base | status |
|---|---|---|---|
| W0 | eval-contract | feat/llm-eval-platform @ 4e7e7765a | merged (feature-reviewer pass; pre-existing reds: Q6Gate x2 w/o local main, TrustLegal payout pin, pah/gaps/checkout copy scripts) |
| W1 | eval-binary-judges, eval-labeler-role, eval-labeling-service | after W0 merge | pending |
| W2 | eval-inline-guard, eval-gateway-routes | after W1 merge | pending |
| W3 | eval-dashboards, eval-admin-labeling-ui, eval-buyer-feedback | after W2 merge | pending |
| W4 | eval-l1-synthetic | after W3 merge | pending |

## Events
- 2026-12-10 LOCK approved; spec-clarify during build: CreateLabeler gateway route added to eval-gateway-routes (human), depends_on += eval-labeler-role
