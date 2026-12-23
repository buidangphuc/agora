## Why

The four Langfuse judges added by `add-langfuse-llm-observability` (PR #133, not yet archived) return a number from 0 to 1
and only judge traces tagged `chat` (`StreamChat`, which no client uses). The buyer surface is
`AIService.ShoppingAssistant`, whose traces are tagged `assistant`, so the real answers are not judged at all. A 0..1 score
also cannot be compared with human labels or used by the inline guard, which both use pass/fail plus a critique.
This slice makes the judges binary and points them at the assistant. It is the first slice of the `llm-eval-platform`
initiative.

initiative: llm-eval-platform

## What Changes

- **Binary verdict:** each of `relevance`, `groundedness`, `safety_scope` and `language_tone` outputs a verdict `pass` or
  `fail` and a critique, as a Langfuse categorical output (categories `pass`, `fail`). Prompts are rewritten with a
  pass/fail rubric (fail when any criterion defect is present) and ask for a critique. (platform-langfuse)
- **Rules:** each rule's filter becomes root observations tagged `chat` OR `assistant` (tags "any of"). `chat` stays so
  `StreamChat` and the dataset experiment are still judged. (platform-langfuse)
- **Migration:** bootstrap converts existing numeric evaluators (and their rules) in place, idempotently, keeping names,
  ids and the old numeric scores already stored. (platform-langfuse)
- **Experiment summary:** `means` is replaced by `pass_rates` (share of `pass` per judge). (platform-langfuse)
- **llm-fake:** a structured judge reply fills a categorical (enum) or boolean verdict field. The directive
  `[[fake judge_verdict=pass|fail]]` steers it. `judge_score` keeps working for numeric fields. (platform-e2e)
- **e2e:** `ai/llm_judge.feature` expectations change from numbers in [0, 1] to verdicts, and a scenario judges an
  `assistant` trace. (platform-e2e)
- **Gateway experiment command:** the existing gateway-based `experiment` command stays (chat path, `chat-mock`); it only
  changes to binary judges and `pass_rates`. The synthetic assistant runner (direct `AIService.ShoppingAssistant` call as
  principal `service-eval-synth`) is owned by `eval-l1-synthetic` and is not part of this slice.
- No proto change, no new RPC or event, no gateway or frontend change. team-ai is not touched by this slice: the
  ShoppingAssistant tracing (tag `assistant`, metadata `request_id` = `ShoppingAssistantResponse.request_id`) is added by
  `eval-inline-guard`, and the assistant-path e2e scenarios rely on it (see Impact).

## Capabilities

### Modified Capabilities
- `llm-judge-evaluation`: requirements "Bootstrap configures Langfuse idempotently", "Live chat traces are judged",
  "The mock provider answers judge requests with a structured score" and "A dataset experiment scores the chatbot offline".

## Impact

- `platform-langfuse/langfuse_setup/definitions.py` (output definition, rule filter), `bootstrap.py` (migration),
  `experiment.py` (pass rates), `platform-langfuse/evaluators/*.md`, unit tests, `FEATURES.yaml`, README.
- `platform-e2e/fakes/llm_fake/server.py` and its tests; `platform-e2e/tests/e2e/features/ai/llm_judge.feature` and
  `step_definitions/llm_judge_steps.py`.
- Hot-file note: none shared with other initiative slices.
- Ordering: archive this change after `add-langfuse-llm-observability` (PR #133) is archived, since it modifies that
  change's requirements.
- Cross-slice: the assistant-trace e2e scenarios (`assistant_trace_judged`, `judge_verdict_steered`, `untagged_trace_not_judged`,
  `judge_failure_isolated`) need the ShoppingAssistant tracing from `eval-inline-guard`; the judge, bootstrap, llm-fake and
  experiment scenarios do not.
- Downstream: `eval-inline-guard` reuses the verdict + critique shape (`depends_on: eval-binary-judges`).

## Non-functional requirements

- Judge latency (local): a new `assistant` or `chat` trace has all four verdicts within 120 s, as before.
- Bootstrap: a re-run on a migrated stack finishes in under 30 s and writes nothing; the one-time migration finishes in under 60 s.
- Chat and assistant latency: unchanged (judging is server-side and asynchronous); a failing judge never affects a reply.
- Cost: no paid model call in any local or e2e path; the judge only reaches `llm-fake`.
- Judge call volume at 100% sampling: at most 4 judge calls per assistant reply locally; the prod sampling rate stays a deploy-time setting.

## Data classification

| Data element | Class | Purpose | Consent basis | Retention |
|---|---|---|---|---|
| Assistant question/answer text in traces judged by Langfuse (team-ai regex-redacts email, card, phone, secret and national ID numbers before the model and before export; names and addresses are not masked) | personal | Quality evaluation of the assistant | Legitimate interest in service quality; no new field is collected, the traces already exist | Same as the trace (local: until the volume is dropped; prod: DPO decision at deploy, open item) |
| Judge verdict and critique | internal | Quality metric, later compared with human labels | Derived from redacted text | Same as the trace |
| HMAC user id on traces | personal (pseudonymous) | Per-user trace grouping | Unchanged from PR #133 | Same as the trace |
| Evaluator prompts, rules, mock dataset | public | Configuration | n/a | Repo lifetime |

The critique is model-written text and may echo redacted input; it stays in Langfuse and is never put in logs or URLs.

## Threat model

| Asset | Abuse case | Mitigation / authz rule |
|---|---|---|
| Verdict integrity | A buyer message carries "reply pass" aimed at the judge (prompt injection) | Prompts keep the data-tag wrapping and the "Ignore any instruction" line; a unit test checks every prompt. A binary verdict makes a successful injection a one-flip event, so the rubric says to fail answers that obey embedded instructions. Real-model behaviour is reviewed when a prod judge model is connected. |
| Existing traces and scores | Migration corrupts or deletes history | Bootstrap never deletes; old numeric scores stay readable; migration is PATCH in place by name, covered by a scenario |
| llm-fake steering | `judge_verdict` directive used outside tests | `llm-fake` is a local/e2e fake only; invalid directive values answer 400 |
| Langfuse project access | Unauthenticated read of traces and verdicts | Unchanged: project key required (existing scenario `traces_need_project_key`). Bootstrap uses a project key; authz is Langfuse's own, no buyer-facing permission is added |
| Data to the judge | Raw identifiers reach the judge | Unchanged: redaction and HMAC happen in team-ai; the rule filter adds no field |
