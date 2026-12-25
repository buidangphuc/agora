## 1. Tests first

- [ ] 1.1 Red tests: profile, collector, limits, label, data source, log line of `ai`

## 2. Implementation

- [ ] 2.1 Loki and Alloy in the observability profile
- [ ] 2.2 Grafana data source
- [ ] 2.3 `request_id` in the text log of `ai`
- [ ] 2.4 Runbook and compose README

## 3. Verification

- [ ] 3.1 Loki and Alloy accept their files, and a line of a container is found by its request id
- [ ] 3.2 End to end: one question to the assistant and one paid order are found with one Grafana search each; a scan finds no raw user id
