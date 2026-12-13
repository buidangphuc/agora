# initiative-build — llm-eval-platform

integration: worktree /Users/phuc.buidang/Documents/agora-evals, branch feat/llm-eval-platform (base feat/langfuse-llm-observability, PR #133 open)
slice worktrees: /Users/phuc.buidang/Documents/agora-evals-<slice>, branch asdlc/<slice> (human decision 2026-12-10)
execution: one Workflow per wave (human decision 2026-12-10); heavy commands via ~/.cache/agora-env/buildlock.sh
e2e: per-slice step checks collection/red only; real e2e runs once per wave on the integration branch (single feature env), then at converge

| wave | slices | base | status |
|---|---|---|---|
| W0 | eval-contract | feat/llm-eval-platform @ 4e7e7765a | merged (feature-reviewer pass; pre-existing reds: Q6Gate x2 w/o local main, TrustLegal payout pin, pah/gaps/checkout copy scripts) |
| W1 | eval-binary-judges, eval-labeler-role, eval-labeling-service | feat/llm-eval-platform @ b0db5de09 | merged (labeling-service privacy pass after fix round; p95 EB-11 green in last run) |
| W2 | eval-inline-guard, eval-gateway-routes | feat/llm-eval-platform @ b0db5de09 (started early) | running (wf_ef61c567-714) |
| W3 | eval-dashboards, eval-admin-labeling-ui, eval-buyer-feedback | feat/llm-eval-platform @ b0db5de09 (started early) | running (wf_ef61c567-714) |
| W4 | eval-l1-synthetic | asdlc/eval-inline-guard tip + feat/llm-eval-platform (started early, human 2026-12-11) | running (wf_de3a1442-c62) |

## Events
- 2026-12-10 LOCK approved; spec-clarify during build: CreateLabeler gateway route added to eval-gateway-routes (human), depends_on += eval-labeler-role
- 2026-12-10 W1 paused on human request. Slice branches (unmerged): asdlc/eval-binary-judges at 2735d793d (tasks 1.1-1.3 committed),
  asdlc/eval-labeler-role at f176246dc (1.1-1.5 committed), asdlc/eval-labeling-service at 1939b859b (1.1-1.5 green, 1.6 red committed;
  uncommitted implementer work in team-eval/internal/{rpc,store} left as is). Resume: Workflow scriptPath eval-wave-build-*.js with
  resumeFromRunId wf_52b1f080-e73 and the W1 args (agents re-detect committed tasks as covered).
- 2026-12-11 human: start W2+W3 early in a second workflow (WIP 8, two build workflows at once allowed this time); code against interfaces.md; merge stays in DAG order, compose/pyproject conflicts resolved at merge. eval-l1-synthetic still waits for eval-inline-guard.
- 2026-12-11 PAUSED by human ("tạm dừng"). W1: eval-binary-judges + eval-labeler-role merged; eval-labeling-service fix round done, task 1.5
  doubles/shortfalls red tests committed (ad971a0d0), implementer stopped mid-way (uncommitted edits may exist in its worktree); p95 EB-11 to be
  re-measured on an idle machine (human: keep FK). W2/W3 early: eval-buyer-feedback built (896d82d57, waits for gateway-routes merge);
  inline-guard (1.1-1.5), gateway-routes (1.1-1.3), dashboards (1.1), admin-labeling-ui (1.1-1.3) approved, workflow wf_be64bbc3-5db stopped mid-run.
  Resume: implementer for labeling-service 1.5, then re-run the 4 W2/W3 slices with args.done.
- 2026-12-11 resumed: implementer labeling-service 1.5 + workflow wf_be64bbc3-5db (4 early W2/W3 slices) relaunched.
- 2026-12-11 W1 fully merged (789791d46). Live e2e of W1 deferred to run together with W2 (labeling-service e2e goes through the gateway routes).
- 2026-12-11 W2/W3 early round 2 done: buyer-feedback built; inline-guard, gateway-routes, admin-labeling-ui built but feature-review fail on converge items; dashboards stuck at 1.4 (task-level write-set). Four parallel converge-fix agents launched (stale pin tests + exempt, features planned/covered_by, notes pointers, dashboards tooltip rule + remaining tasks, admin /admin/eval/batches page + labeler persona in features schema).
- NEEDS_HUMAN doc: eval-admin-labeling-ui proposal says 'No new cookie' but the change adds flag cookie admin_session.mcp (value 1, no personal data); spec-clarify at converge.
- 2026-12-12 live e2e W1+W2 (env `evals`, slot 2, gateway :40080): `DOCKER_HOST=unix:///Users/phuc.buidang/.orbstack/run/docker.sock EVAL_ANALYTICS_EXPORT_HOST_DIR=<dir> ~/.cache/agora-env/buildlock.sh platform-e2e/.venv/bin/python scripts/devenv/agora_env.py up evals --services team-eval,team-gateway,team-identity,team-ai,modelserve-router,tei-fake --with flipt,langfuse-web,langfuse-worker,llm-fake --overlay platform-e2e/compose/eval-labeling.override.yaml --overlay platform-e2e/compose/llm-fake.override.yaml --overlay <langfuse-dual.override.yaml> --src <WT>`; the last overlay (uncommitted, env-only) sets `LANGFUSE_MIGRATION_V4_WRITE_MODE=dual` on langfuse-web and langfuse-worker. NEEDS_HUMAN: Langfuse 4.88 runs `events_only` by default, which rejects `trace-create` on `/api/public/ingestion` and returns 404 on `/api/public/traces` and `/api/public/traces/{id}`; team-eval's snapshot poller and CreateBatch read exactly those endpoints (`team-eval/internal/langfuse/client.go:200,289`), so team-eval reads no trace on the committed stack. Decide: dual write mode in `platform-core/infra/docker-compose.yaml`, or move team-eval to the v4 read API. Run stopped when the OrbStack Docker daemon stopped answering (`docker version` hangs) after ~11 h; eval/ groups ran, ai/assistant_*, security/eval_gateway_routes, identity/labeler_role, llm_judge and the two browser features did not run.
- 2026-12-12 PAUSED by human ("finish what is running, then stop"). State at pause:
  - Integration feat/llm-eval-platform has W0, W1, W2 (gateway-routes, inline-guard), W3 buyer-feedback + admin-labeling-ui.
  - NOT merged: asdlc/eval-dashboards (code 1.1-1.8 done; spec breach-as-red-points clarified 8b80e5ce8 per human; LOCK digest must be refreshed at merge; e2e 2.x not run), asdlc/eval-l1-synthetic (W4 early: 1.1 approved, 1.2 code approved but red_first not run because buildlock was busy; rerun gate then continue 1.3+).
  - Live e2e W1+W2 partial: 63 scenarios green only with an uncommitted Langfuse dual-mode overlay; FEATURES not flipped. Harness fixes 78637ef97 efee56eba 9cd860958 6ec54bfb9.
  - NEEDS_HUMAN: Langfuse 4.88 events_only mode rejects trace-create and 404s /api/public/traces which team-eval reads (client.go:200,:289): set LANGFUSE_MIGRATION_V4_WRITE_MODE=dual in platform-core compose, or move team-eval to the v4 read API.
  - Snapshot poller throughput suspected (100-150 seeded traces not snapshotted in 180s: EB-03, EC-01/04/05/19, ER-25); rerun on an idle machine before calling it a product bug.
  - Not run yet: eval_gateway_routes, assistant_guard/arms/metrics/synthetic_tag, labeler_role, llm_judge, buyer_ai_surfaces, admin_eval_labeling_ui; eval_ops etc. red only from the Docker hang.
  - Env `evals` NOT torn down (Docker daemon hung after ~11h): once Docker answers, run agora_env.py down evals from this worktree.
- 2026-12-13 live e2e all 10 slices (env `evals`, torn down): 304/325 scenarios green in their latest run; 262 FEATURES entries flipped to automated (features-check valid, 98%). Product fixes red-first: team-ai /metrics serves assistant metrics, team-ai trace root carries redacted question and reply, team-eval RecordEvalRun only for service-team-ai, platform-langfuse runner installs grpcio, team-frontend assistant page passes signedIn, team-frontend-admin sends a labeler home to /label, Grafana provisioning dirs, ab-arms P95 series named by arm. Red left (21): guard flag path x9 incl. metrics (no judge call without grounded cards), arms model_target/prompt_version overrides (LLMInstance.ainvoke has no override), direct-gRPC no-principal x3 (Unauthenticated by design), gateway service-principal spoof (ConsentLookupService not mounted, 404), llm_judge untagged trace (no untagged team-ai trace path), dashboards UI x4 (legend gradient, row colour, breach legend vs points, arm colour still differs) and no-guarded-replies (live team-ai series in Prometheus). spec_sync --strict green only for eval-contract and eval-labeling-service; the rest fail on unmapped spec scenarios and the planned reds. Spec drift: eval-dashboards says public.labels, table is public.eval_labels. EB-11 and EB-22 Go p95 tests pass (<200 ms, <300 ms); CreateLabeler p95 681 ms, GetUserConsent p95 445 ms.
- 2026-12-13 human decisions on the 21 live-e2e reds (after run at dcff9bd8d, 304/325 green, 262 FEATURES flipped):
  - Guard flag path: keep spec (guard judges LLM-generated replies only); flag e2e scenarios seed grounded listings so replier+judge run; measure flag p95 there.
  - Arm overrides: implement model-target and prompt-version overrides in the assistant LLM call, test-first.
  - No-principal direct gRPC: keep Unauthenticated; spec-clarify the 3 scenarios (refused, no trace).
  - labeler_role client-supplied service principal at gateway: accept 404 (ConsentLookupService is internal-only); spec-clarify; team-identity unit test keeps the principal-ignored check.
  - llm_judge untagged trace: scenario seeds an untagged trace via Langfuse ingestion and asserts no score.
  - spec_sync: review each unlinked scenario; user-facing → add e2e; internal with unit test → VERIFIED BY in spec; refresh LOCK digests for changed specs.
  - Dashboards "no guarded replies": e2e overlay drops team-ai eval_guard_* scrape (or the team-ai job) so only fixture series remain.
  - Dashboards breach step must check red points per the clarified spec, not the legend colour.
