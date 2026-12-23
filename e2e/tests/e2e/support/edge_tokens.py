"""Sign bearer tokens with the LOCAL dev identity key (edge-route-policy scenarios).

The key is the one the root `infra/compose/services.yaml` hands to identity for
local runs (JWT_PRIVATE_KEY / JWT_KID). It is read from that file at run time, never
copied into the tests, and only ever works against the local stack. Signing shells out
to `openssl` so no JWT library is needed in the e2e venv.
"""

from __future__ import annotations

import base64
import json
import subprocess
import tempfile

from tests.e2e.support import pear_edge_support as pe


def _b64(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def _dev_key() -> tuple[str, str]:
    env = pe.compose_env("identity")
    key, kid = env.get("JWT_PRIVATE_KEY", "").strip("'"), env.get("JWT_KID", "")
    if not key.startswith("-----BEGIN ") or not kid:
        raise RuntimeError("no local JWT_PRIVATE_KEY / JWT_KID in infra/compose/services.yaml")
    return key.replace("\\n", "\n"), kid


def sign_dev_token(claims: dict) -> str:
    """RS256 JWT over `claims` exactly as given (no exp/sub is added when omitted)."""
    pem, kid = _dev_key()
    header = {"alg": "RS256", "typ": "JWT", "kid": kid}
    signing_input = f"{_b64(json.dumps(header).encode())}.{_b64(json.dumps(claims).encode())}"
    with tempfile.NamedTemporaryFile("w", suffix=".pem") as keyfile:
        keyfile.write(pem)
        keyfile.flush()
        sig = subprocess.run(
            ["openssl", "dgst", "-sha256", "-sign", keyfile.name],
            input=signing_input.encode(),
            capture_output=True,
            check=True,
        ).stdout
    return f"{signing_input}.{_b64(sig)}"
