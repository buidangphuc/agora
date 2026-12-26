"""Helpers for the frontend-legal-pages e2e features (change frontend-legal-pages).

Black box: pages are read over HTTP or in the browser, the ledger through the gateway
(PrivacyService.ListMyConsents).
"""

from __future__ import annotations

import re

import httpx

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

_TAG = re.compile(r"<[^>]+>")
_COMMENT = re.compile(r"<!--.*?-->", re.S)


def get(base: str, path: str) -> httpx.Response:
    return httpx.get(f"{base.rstrip('/')}{path}", follow_redirects=False, timeout=30)


def visible_text(html: str) -> str:
    return re.sub(r"\s+", " ", _TAG.sub(" ", _COMMENT.sub("", html))).strip()
