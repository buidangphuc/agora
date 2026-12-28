"""Identity auth service: register + login through the gateway.

Login/Register are public. Both return `{ "result": { "token": "<jwt>" } }`; that
token is what the frontend stores in the `session` cookie, so it doubles as the
value we inject for fast browser auth.
"""

from __future__ import annotations

from src.constants import gateway_endpoints as ep
from src.constants import legal_versions as legal

from .base_service import BaseService, GatewayError
from .shop_service import new_shop_name, open_shop


class AuthService(BaseService):
    def register(
        self,
        username: str,
        password: str,
        role: str = "buyer",
        display_name: str = "",
        shop: bool = True,
    ) -> str:
        """Register a user by phone number; returns the JWT. Ignores AlreadyExists by re-login.

        A seller gets a shop unless `shop` is False.
        """
        token = self._register_or_login(username, password, role, display_name)
        if shop and role == "seller":
            open_shop(token, new_shop_name())
        return token

    def _register_or_login(self, username: str, password: str, role: str, display_name: str) -> str:
        try:
            data = self.post(
                ep.AUTH_REGISTER,
                {
                    "phone": username,
                    "password": password,
                    "role": role,
                    "displayName": display_name,
                    **legal.versions(),
                },
            )
            return _token(data)
        except GatewayError as e:
            if e.status != 409:
                raise
            return self.login(username, password)

    def login(self, username: str, password: str) -> str:
        data = self.post(ep.AUTH_LOGIN, {"identifier": username, "password": password})
        token = _token(data)
        if not token:
            raise RuntimeError(f"Login for {username!r} returned no token")
        self.set_token(token)
        return token


def _token(data: dict) -> str:
    return (data.get("result") or {}).get("token", "")
