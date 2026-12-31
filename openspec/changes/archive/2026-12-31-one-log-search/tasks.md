## 1. Tests first

- [x] 1.1 Red tests: profile, collector, limits, label, data source, log line of `ai`

## 2. Implementation

- [x] 2.1 Loki and Alloy in the observability profile
- [x] 2.2 Grafana data source
- [x] 2.3 `request_id` in the text log of `ai`
- [x] 2.4 Runbook and compose README

## 3. Verification

- [x] 3.1 Loki and Alloy accept their files, and a line of a container is found by its request id
- [x] 3.2 End to end: one question to the assistant and one paid order are found with one Grafana search each; a scan finds no raw user id
