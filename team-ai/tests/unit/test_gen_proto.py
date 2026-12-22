import re
from pathlib import Path

import pytest

from scripts import gen_proto

CONTRACT = Path(__file__).resolve().parents[3] / "platform-core" / "packages" / "proto"


def test_protos_come_from_the_platform_core_contract() -> None:
    protos = gen_proto.collect_protos()

    assert protos
    assert all(p.is_relative_to(CONTRACT) for p in protos)
    assert {p.parts[-3] for p in protos} == set(gen_proto.PACKAGES)


def test_collected_protos_include_every_package_they_import() -> None:
    imported = {
        name
        for p in gen_proto.collect_protos()
        for name in re.findall(r'^import "platform/(\w+)/', p.read_text(), re.MULTILINE)
    }

    assert imported <= set(gen_proto.PACKAGES)


def test_codegen_without_the_contract_fails(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.setattr(gen_proto, "PROTO_DIR", tmp_path)

    assert gen_proto.main() == 1
    assert str(tmp_path) in capsys.readouterr().err
