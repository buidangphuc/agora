"""Steps for listing/listing_image_upload.feature (change listing-stock-and-tracking-integrity)."""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import kyc_documents_support as kyc
from tests.e2e.support import oic_order_support as s

PNG = (
    b"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00"
    b"\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x9a\xa0\xa0"
    b"\x00\x00\x00\x00IEND\xaeB`\x82"
)


def _request(oic, seller: str, content_type: str, filename: str):
    return s.post(
        oic,
        oic.actors[seller],
        s.LISTING,
        "GetImageUploadUrl",
        {"contentType": content_type, "filename": filename},
    )


@given(parsers.parse('a seller "{name}" with no listings'))
def given_seller(oic, name):
    s.register(oic, name, "seller")


@when(
    parsers.parse(
        '"{seller}" requests an image upload URL for "{ctype}" with the filename "{filename}"'
    )
)
def when_request_url(oic, seller, ctype, filename):
    resp = _request(oic, seller, ctype, filename)
    oic.data["grant"] = s.ok(resp)
    assert oic.data["grant"].get("uploadUrl"), resp.text


@when(parsers.parse('"{seller}" PUTs a PNG body to that URL with the content type "{ctype}"'))
def when_put(oic, seller, ctype):
    oic.data["put"] = kyc.http_put(oic.data["grant"]["uploadUrl"], PNG, ctype)


@when(
    parsers.parse(
        '"{seller}" requests image upload URLs for "{a}", "{b}" and an empty content type'
    )
)
def when_request_disallowed(oic, seller, a, b):
    oic.data["disallowed"] = [_request(oic, seller, c, "x.bin") for c in (a, b, "")]


@then(parsers.parse("storage refuses the PUT with status {status:d}"))
def then_storage_refuses(oic, status):
    got = oic.data["put"]
    assert got.status_code == status, f"storage answered {got.status_code}: {got.text[:300]}"


@then("no object exists under the image key")
def then_no_object(oic):
    public_url = oic.data["grant"].get("publicUrl", "")
    assert public_url, oic.data["grant"]
    got = kyc.http_get(public_url)
    assert got.status_code == 404, f"expected no object under the key, got HTTP {got.status_code}"


@then(parsers.parse('each request fails with "{code}" and returns no upload URL'))
def then_each_fails(oic, code):
    for resp in oic.data["disallowed"]:
        assert s.code_of(resp) == code, f"HTTP {resp.status_code}: {resp.text[:300]}"
        body = resp.json() if resp.content else {}
        assert not body.get("uploadUrl"), resp.text
