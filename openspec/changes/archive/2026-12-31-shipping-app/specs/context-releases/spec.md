## MODIFIED Requirements

### Requirement: The browser of a buyer calls the gateway on the host of the buyer app

The session and the consent of a buyer are cookies of the host of the buyer app and SHALL NOT be sent to another host. So the ingress of `buyer` SHALL lead exactly `/api/track` and `/api/events/live` to `gateway`, and the buyer app of an environment SHALL be built with its own host as the
address that its browser code calls. Every other path of that host SHALL stay with the buyer app, and no other app SHALL get such a route.

#### Scenario: The buyer host leads the calls of the browser to the gateway

- **WHEN** the ingresses of an environment are rendered
- **THEN** the host of the buyer app leads the two paths to `gateway` and the rest to `buyer`, and the hosts of the other services lead only to themselves
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` `test_the_buyer_host_leads_the_calls_of_the_browser_to_the_gateway`

#### Scenario: Every address is the https host of its environment

- **WHEN** the build addresses of the four apps are read
- **THEN** the browser code of `buyer` calls the host of `buyer`, and that of `seller`, `admin` and `shipping` the host of `gateway`
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` `test_every_address_is_the_https_host_of_its_environment`
