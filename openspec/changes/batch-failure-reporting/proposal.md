## Why

The nightly recommendation batches report some failures as success and some successes as failure:

- A refused or failed recsys run does not refresh the serving generation's TTL, so after two bad nights the served
  keys expire and the home row is empty.
- An error while reading the evaluation timestamps is reported as "no usable holdout" and exits 0, so the model stops
  updating while the job stays green.
- A Redis or Qdrant error while old generations are deleted marks the generation that is already serving as rejected,
  and the registry then disagrees with serving.
- The featurestore prints `parity ok` for an empty export, because it compares zero rows with zero rows.

## What Changes

- Any refused or failed recsys run refreshes the TTL of the serving and previous generations, then raises its error.
- A timestamp read error fails the run.
- Failures after the serving switch are logged; the published models are still applied.
- Parity exits 3 when `user_activity` or `item_popularity` is empty, or when any view loses more than
  `FEATURESTORE_MAX_ROW_DROP_PCT` percent (default 50) of its rows against the last accepted run.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `recsys-auto-train`: refused and failed runs, evaluation read errors, cleanup after the switch.
- `feature-materialization`: row count checks in parity.
- `item-attributes`: a listing export that disappears fails the run.

## Impact

- `platform-recsys/recsys/{pipeline,publish}.py`, `platform-featurestore/featurestore/{cli,job,parity,settings}.py`,
  `docker-compose.services.yaml`, both READMEs and FEATURES.yaml files.
- A real drop above the threshold needs one run with a higher `FEATURESTORE_MAX_ROW_DROP_PCT`; until then every run is
  refused. A refused run is marked before the online write but still writes its keys, like the rest of parity.
- `platform-e2e`: the nightly chain accepts an early snapshot refused only because no event is that old.

## Non-goals

Stopping the online write of a refused run; retrying failed cleanup steps (the next publish drops what is left).

## Data classification

No new data. Manifests gain a boolean and the threshold; the new log lines and refusal lines hold view names, counts and error class names,
never a user id.

## Non-functional requirements

- Reliability: a refused or failed run leaves the serving generation readable for its full lifetime; the refusal is visible as a non-zero exit code.
- Performance: the drop check compares row counts already in the two manifests, so it adds no query over the data.
- Operability: the drop threshold is one setting, `FEATURESTORE_MAX_ROW_DROP_PCT`, documented in the README.

## Threat model

- No new endpoint, credential or personal data. The jobs read and write the same Redis, Qdrant and object storage as before.
- Log lines name the run, view and generation, never a user id.
- An operator who sets the threshold to 100 accepts a shrunken export; the setting is read from the job's own environment only.
