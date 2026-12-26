## 1. Gate and selection

- [x] 1.1 [unit] Red tests: healthy after the e2e, red restores, unchanged, first release, once more, limit, selection by `services`, owners
- [x] 1.2 `release_e2e.py`, `release_scenarios.py`, `deploy.py`; `FEATURES.yaml` and `features.py`

## 2. Every service

- [x] 2.1 [unit] Red tests: stores, credentials, worker, volume, hosts, strict mode, images of Python services
- [x] 2.2 Chart, stores, settings, `ci.yaml` files, forms, `ci.py`

## 3. Rules

- [x] 3.1 [unit] Red tests of the hooks
- [x] 3.2 `pre-push`, `guard-flow.py`; `docs/asdlc/README.md` section 2a, skills and agents

## 4. Proof on kind, 2026-12-26

- [x] 4.1 Every service runs in both environments
  Evidence: the CI built nine new contexts green in one run; 39 Applications Synced and Healthy; the kind node used 6.0 GiB idle and at most 6.4 GiB during the whole suite, of 11.7 GiB.
- [x] 4.2 The whole suite is green in `staging` twice
  Evidence: by hand 160 cases in 3 min 22 s, one red (`ai` ran into its time limit at half a CPU; green alone three times, limit raised to one CPU), and the serial case green. Then through the gate, all contexts in one call: 160 and 1 green at the first try, in 3 min 16 s and 42 s. 10 scenarios are left out with their reason.
- [x] 4.3 A bad release comes back
  Evidence: `growth` with a wrong broker address for `promotion` in `staging`: its pods were healthy, 7 of 40 cases were red twice, and the last healthy release was back with the right address after 10 min 20 s in all. No other context changed.
