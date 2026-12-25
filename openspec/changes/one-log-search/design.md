## Decision: Grafana Loki with Grafana Alloy

| | Loki | The OpenSearch that already runs |
|---|---|---|
| Memory | about 150 MB for one process | a heap of 512 MB that product search needs; logs would compete with it |
| Setup | one file; Grafana has the data source built in | an index template, a deletion policy, and a plugin that Grafana has to download |
| Limits | retention and line size are settings | a policy on rolled-over indices |
| Risk | one more container in the profile | a log burst slows or fills the index of product search |

Loki is chosen. It indexes labels only, so the request id is found by a text filter over at most 24 hours of lines.

Promtail is at its end of life, and the OpenTelemetry collector of the profile cannot name the compose service of a container log file, so Alloy reads
the Docker API.

## Limits

Loki has no limit on the bytes it stores. The bound comes from three settings: 24 hours, 16 KB per line, and 200 lines per second and service with a
burst of 20,000. A test run writes bursts, which pass. A service that loops on an error loses lines instead of filling the disk. Loki also stops writing
when the disk is 90 percent full.

## Access

The Docker socket gives full control over Docker, also when it is mounted read-only. Alloy therefore runs only in the local profile, publishes no port
and does not run as root: user 473 with group 0, which owns the socket on Docker Desktop and OrbStack. On Linux, set `DOCKER_GID` to the group of
`/var/run/docker.sock`.
