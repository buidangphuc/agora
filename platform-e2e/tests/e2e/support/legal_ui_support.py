"""Helpers for the frontend-legal-pages e2e features (change frontend-legal-pages).

Black box: pages are read over HTTP or in the browser, the ledger through the gateway
(PrivacyService.ListMyConsents), and "calls the gateway received" from the team-gateway
container log (docker logs, one `edge.request` line per call naming the procedure).
"""

from __future__ import annotations

import re
import time
from datetime import datetime, timezone

import httpx

from tests.e2e.support import pear_edge_support as pe

SLUGS = (
    "dieu-khoan-su-dung",
    "chinh-sach-bao-mat",
    "quy-che-hoat-dong",
    "chinh-sach-doi-tra",
    "hang-cam-kinh-doanh",
    "giai-quyet-khieu-nai",
    "dieu-khoan-nguoi-ban",
)
RMA_TARGET = "/chinh-sach-doi-tra"

RECORD_PROC = "PrivacyService/RecordConsent"

_TAG = re.compile(r"<[^>]+>")
_COMMENT = re.compile(r"<!--.*?-->", re.S)


def mark() -> str:
    """UTC timestamp usable as `docker logs --since`."""
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%fZ")


def gateway_calls(procedure: str, since: str) -> int:
    """Gateway log lines naming `procedure` since `since`."""
    proc = pe.docker("logs", "--since", since, pe.gateway_container(), check=False)
    text = proc.stdout + proc.stderr
    return sum(1 for line in text.splitlines() if procedure in line)


def settle_gateway_log() -> None:
    time.sleep(2.0)


def get(base: str, path: str) -> httpx.Response:
    return httpx.get(f"{base.rstrip('/')}{path}", follow_redirects=False, timeout=30)


def visible_text(html: str) -> str:
    return re.sub(r"\s+", " ", _TAG.sub(" ", _COMMENT.sub("", html))).strip()


def sitemap_legal_urls(base: str) -> list[str]:
    resp = get(base, "/sitemap.xml")
    assert resp.status_code == 200, f"/sitemap.xml -> {resp.status_code}"
    locs = re.findall(r"<loc>\s*([^<\s]+)\s*</loc>", resp.text)
    return [u for u in locs if u.rstrip("/").rsplit("/", 1)[-1] in SLUGS]
