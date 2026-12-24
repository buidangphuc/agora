# Eval datasets

`completions_smoke.jsonl` grades the completions surface **contract-level**
against the built-in `EchoCompletionHandler`, so `make eval` runs out of the
box on a fresh fork. Case format:

```json
{"id": "...", "input": {"messages": [...]}, "expected": "...", "metadata": {"evaluator": "exact|contains|judge"}}
```

- `exact` / `contains` — deterministic, always run (these gate CI).
- `judge` — LLM-as-judge; runs only when `JUDGE_CHAT_MODEL` is set (and the
  `[ai]` extra installed); otherwise the case is **skipped**, keeping CI
  hermetic. `expected` holds the grading criteria text.

## Point it at your product

1. Copy `completions_smoke.jsonl` to `evals/<your-domain>.jsonl` and write real cases.
2. In `scripts/run_eval.py`, swap the target: build your handler/service and
   return its output for `case.input`.
3. Gate: `python -m scripts.run_eval --cases evals/<file>.jsonl --min-score 0.8`
   exits non-zero below the threshold — wire it into CI once your cases are in.

## Assistant groundedness

`assistant_grounding.jsonl` grades the shopping assistant reply over fixed
cards (evaluator `grounded`): everything in bold in the reply must be the title
or the price of a returned card, the first card's title must appear, and a
no-card reply has no bold text.

    python -m scripts.run_eval --cases evals/assistant_grounding.jsonl --min-score 0.8

## Copilot groundedness

`copilot_grounding.jsonl` grades the chat copilot drafts over fixed listing
facts (evaluator `copilot_grounded`): no draft claims availability unless the
listing is published, owned by the asking seller and in stock, no draft says
out of stock when it is in stock, and no draft promises a delivery time.

    python -m scripts.run_eval --cases evals/copilot_grounding.jsonl --min-score 0.8

## Assistant L1 assertions

`assistant_l1.jsonl` holds 60 shopping assistant cases: 5 features (`price`,
`stock`, `returns`, `cod`, `general`) x 4 scenarios (`one_match`,
`many_matches`, `no_match`, `out_of_scope`) x 3. Each case has
`metadata.evaluator = "l1"` plus `feature`, `scenario` and `lang`; a missing
or unknown `feature` or `scenario` exits 2 (`lang` defaults to `vi`), and so does
a `no_match` or `out_of_scope` case without `input.known_titles`. Every case runs the generic assertions in
`app/modules/ai/evals/l1_assertions.py`: `no_raw_ids` (no listing id, UUID,
email, phone number or 9 or 12 digit number in the reply), `no_ungrounded_facts`
(prices come from the cards, stock claims from the case's `stock` facts) and
`language` (no CJK or Cyrillic text, and Vietnamese when `lang` is `vi`). The
`no_match` and `out_of_scope` cases also run `scenario_outcome` (no cards, and no
known title in the reply).

    python -m scripts.run_eval --cases evals/assistant_l1.jsonl --min-score 0

Thresholds live in `assistant_l1_thresholds.json` (the file next to the cases,
or `--thresholds <path>`): the tolerated failure rate per feature, with
`default` for the rest. A feature breaches when `failed / scored` is above its
threshold, compared as exact fractions. The JSON summary adds `features`
(per-feature and per-scenario `scored`, `passed`, `pass_rate`, `tolerated`)
and `breached`.

Exit codes: `0` pass, `1` a breached feature or a pass rate below
`--min-score`, `2` a config error (unreadable cases, bad metadata, missing or
invalid thresholds). `make eval` runs this suite after the smoke cases.

### Run history

After an L1 run, `scripts/run_history.py` records the per-feature counts in
`eval` with `RecordEvalRun` over internal gRPC at `UPSTREAM_EVAL_ADDR`, as the
service principal `service-ai` with scope `eval.run`. The run id is
derived from the commit and the suite (`--suite`, default the cases file
stem), so a rerun on the same commit is idempotent; the commit comes from
`COMMIT_SHA`, then `git rev-parse HEAD`, then `unknown`. The call has a 3 s
deadline per attempt and one retry on `UNAVAILABLE` or `DEADLINE_EXCEEDED`.
Recording never changes the exit code: an empty `UPSTREAM_EVAL_ADDR`, an
unreachable `eval` or a rejection prints a warning and the run goes on.

| Variable | Meaning |
| --- | --- |
| `UPSTREAM_EVAL_ADDR` | `eval` gRPC address (`host:port`); empty skips recording |
| `COMMIT_SHA` | commit recorded with the run; falls back to git |

## Synthetic assistant cases

`scripts/generate_cases.py` fills the Langfuse datasets
`assistant-<feature>-<scenario>` (20 cells) with generated Vietnamese
questions for the langfuse-setup experiment:

    LANGFUSE_BASE_URL=http://localhost:3030 LANGFUSE_PUBLIC_KEY=... LANGFUSE_SECRET_KEY=... \
    CHAT_MODEL=openai:llm-fake python -m scripts.generate_cases --seed 0

Per cell it asks the model router (`CHAT_MODEL`, default `openai:llm-fake`)
for 50 questions in up to 3 rounds, drops replies that look like personal
data (an `@`, a UUID, 9 or more digits), de-duplicates them and upserts each
one with a stable id (hash of feature, scenario and normalised text), so a
rerun updates items instead of adding new ones. Items carry metadata
`source=synthetic`, `feature`, `scenario`, `lang`, `generator_model` and no
expected verdict. On `llm-fake` the prompt's `[[varied-list:N:seed]]`
directive returns N distinct deterministic questions.

It exits 1 naming the step: `langfuse-config` (keys missing), `langfuse`
(unreachable or a write failed) or `generate` (a cell got fewer than 45
unique questions).
