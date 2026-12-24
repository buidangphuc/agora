"""Sign bearer tokens with the LOCAL dev identity key (edge-route-policy scenarios).

The key is the one the root `infra/compose/services.yaml` hands to identity for
local runs (JWT_PRIVATE_KEY / JWT_KID). It is read from that file at run time, never
copied into the tests, and only ever works against the local stack. Signing shells out
to `openssl` so no JWT library is needed in the e2e venv.
"""

from __future__ import annotations








