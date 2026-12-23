from typing import Any

import httpx

from langfuse_setup.errors import StepError

TIMEOUT = 30.0


class LangfuseApi:
    def __init__(
        self,
        base_url: str,
        public_key: str,
        secret_key: str,
        transport: httpx.BaseTransport | None = None,
    ):
        self._client = httpx.Client(
            base_url=base_url,
            auth=(public_key, secret_key),
            timeout=TIMEOUT,
            transport=transport,
        )
        self.writes = 0

    def close(self) -> None:
        self._client.close()

    def request(self, step: str, method: str, path: str, *, ok_404: bool = False, **kwargs: Any) -> Any:
        if method != "GET":
            self.writes += 1
        try:
            resp = self._client.request(method, path, **kwargs)
        except httpx.HTTPError as exc:
            raise StepError(step, f"request failed ({type(exc).__name__})") from None
        if resp.status_code == httpx.codes.NOT_FOUND and ok_404:
            return None
        if resp.status_code in (httpx.codes.UNAUTHORIZED, httpx.codes.FORBIDDEN):
            raise StepError(step, f"credentials rejected (HTTP {resp.status_code})")
        if resp.status_code >= httpx.codes.BAD_REQUEST:
            raise StepError(step, f"HTTP {resp.status_code} on {method} {path}", resp.status_code)
        if not resp.content:
            return None
        try:
            return resp.json()
        except ValueError:
            raise StepError(step, f"non-JSON response on {method} {path}") from None

    def health(self) -> dict:
        try:
            resp = self._client.get("/api/public/health")
        except httpx.HTTPError as exc:
            raise StepError("health-check", f"Langfuse unreachable ({type(exc).__name__})") from None
        if resp.status_code != httpx.codes.OK:
            raise StepError("health-check", f"HTTP {resp.status_code}")
        try:
            return resp.json()
        except ValueError:
            return {}

    def paginate_cursor(self, step: str, path: str, params: dict | None = None) -> list[dict]:
        items: list[dict] = []
        query = dict(params or {})
        query.setdefault("limit", 100)
        while True:
            page = self.request(step, "GET", path, params=query)
            items.extend(page.get("data", []))
            cursor = (page.get("meta") or {}).get("cursor")
            if not cursor:
                return items
            query["cursor"] = cursor

    def paginate_pages(self, step: str, path: str, params: dict | None = None) -> list[dict]:
        items: list[dict] = []
        query = dict(params or {})
        query["limit"] = 100
        page_no = 1
        while True:
            query["page"] = page_no
            page = self.request(step, "GET", path, params=query)
            items.extend(page.get("data", []))
            total = (page.get("meta") or {}).get("totalPages", 1)
            if page_no >= total or not page.get("data"):
                return items
            page_no += 1
