import json

import httpx
import pytest

from langfuse_setup.errors import StepError
from langfuse_setup.experiment import parse_stream, stream_chat

STREAM = "application/connect+json"


def _frame(message, flags=0):
    payload = json.dumps(message).encode()
    return bytes([flags]) + len(payload).to_bytes(4, "big") + payload


def _end(message):
    return _frame(message, flags=2)


XIN, CHAO = _frame({"delta": "xin "}), _frame({"delta": "chao"})
QUOTA = {"error": {"code": "resource_exhausted"}}


def _parse(status, content_type, raw):
    return parse_stream(status, httpx.Headers({"content-type": content_type}), raw)


def _chat(status, content_type, raw):
    def handle(request):
        return httpx.Response(status, headers={"content-type": content_type}, content=raw)

    with httpx.Client(base_url="http://gateway.test", transport=httpx.MockTransport(handle)) as client:
        return stream_chat(client, "tkn", "hi", "r-1", "s-1")


@pytest.mark.parametrize(
    ("status", "content_type", "raw", "expected"),
    [
        pytest.param(200, STREAM, XIN + CHAO + _end({}), ("ok", ["xin ", "chao"]), id="good end"),
        pytest.param(
            200, STREAM, XIN + _end(QUOTA), ("resource_exhausted", ["xin "]), id="error in the end frame"
        ),
        pytest.param(
            200,
            STREAM,
            XIN + _end({"error": {"message": "x"}}),
            ("unknown", ["xin "]),
            id="error without code",
        ),
        pytest.param(
            401, "application/json", b'{"code": "unauthenticated"}', ("unauthenticated", []), id="json body"
        ),
        pytest.param(502, "text/html", b"<html>", ("http_502", []), id="html body"),
        pytest.param(200, STREAM, XIN + CHAO[:-3], ("ok", ["xin "]), id="last frame cut"),
    ],
)
def test_stream_gives_the_error_code_and_the_deltas(status, content_type, raw, expected):
    assert _parse(status, content_type, raw) == expected


def test_a_good_stream_is_a_reply():
    assert _chat(200, STREAM, XIN + CHAO + _end({})) == "xin chao"


@pytest.mark.parametrize(
    ("status", "content_type", "raw", "code"),
    [
        pytest.param(200, STREAM, XIN + _end(QUOTA), "resource_exhausted", id="cut by an error"),
        pytest.param(200, STREAM, _end({}), "ok", id="no delta"),
        pytest.param(502, "text/html", b"<html>", "http_502", id="gateway error"),
    ],
)
def test_a_failed_or_empty_stream_is_not_a_reply(status, content_type, raw, code):
    with pytest.raises(StepError, match=rf"no reply for r-1 \(code {code}\)") as exc_info:
        _chat(status, content_type, raw)
    assert exc_info.value.step == "chat"
