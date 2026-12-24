import pytest

from langfuse_setup.ai import decode_request_id, encode_request


@pytest.mark.parametrize(
    ("message", "user_id", "wire"),
    [
        pytest.param("hi", "", "12 02 68 69", id="message only"),
        pytest.param("hi", "u", "0a 01 75 12 02 68 69", id="user and message"),
        pytest.param("", "", "", id="nothing"),
    ],
)
def test_request_has_the_user_in_field_1_and_the_message_in_field_2(message, user_id, wire):
    assert encode_request(message, user_id) == bytes.fromhex(wire)


@pytest.mark.parametrize(
    ("message", "length"),
    [
        pytest.param("a" * 127, "7f", id="127 bytes"),
        pytest.param("a" * 128, "80 01", id="128 bytes"),
        pytest.param("a" * 300, "ac 02", id="300 bytes"),
        pytest.param("điện thoại", "0f", id="10 characters in 15 bytes"),
    ],
)
def test_message_length_is_a_varint_of_the_utf8_size(message, length):
    assert encode_request(message, "") == b"\x12" + bytes.fromhex(length) + message.encode()


REQUEST_ID = b"\x22\x03r-1"


@pytest.mark.parametrize(
    "before",
    [
        pytest.param(b"", id="nothing"),
        pytest.param(b"\x0a\xc8\x01" + b"\x22" * 200, id="200 byte text"),
        pytest.param(b"\x10\xac\x02", id="varint"),
        pytest.param(b"\x19" + b"\x22" * 8, id="fixed64"),
        pytest.param(b"\x2d" + b"\x22" * 4, id="fixed32"),
    ],
)
def test_request_id_is_found_after_any_other_field(before):
    assert decode_request_id(before + REQUEST_ID) == "r-1"


@pytest.mark.parametrize("reply", [b"", b"\x0a\x02hi\x10\x01"])
def test_a_reply_without_a_request_id_gives_an_empty_one(reply):
    assert decode_request_id(reply) == ""
