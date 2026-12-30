import re
from pathlib import Path

import pytest
import yaml

from scripts import gen_proto

UNIT = Path(__file__).resolve().parents[2]
CONTRACT = UNIT.parents[2] / "contracts"


def test_protos_come_from_the_shared_contract() -> None:
    protos = gen_proto.collect_protos()

    assert protos
    assert all(p.is_relative_to(CONTRACT) for p in protos)
    assert {p.parts[-3] for p in protos} >= set(gen_proto.PACKAGES)


def test_collected_protos_include_every_package_they_import() -> None:
    protos = set(gen_proto.collect_protos())
    imported = {
        CONTRACT / name
        for p in protos
        for name in re.findall(
            r'^import (?:public )?"(platform/[^"]+)"', p.read_text(), re.MULTILINE
        )
    }

    assert CONTRACT / "platform/identity/v1/province.proto" in imported
    assert imported <= protos


def test_codegen_without_the_contract_fails(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.setattr(gen_proto, "PROTO_DIR", tmp_path)

    assert gen_proto.main() == 1
    assert str(tmp_path) in capsys.readouterr().err


def test_local_compose_stack_passes_the_contract_to_the_image_build() -> None:
    stack = yaml.safe_load((UNIT / "ops" / "compose" / "local.yaml").read_text())

    contexts = stack["services"]["api"]["build"].get("additional_contexts", {})

    assert "contract" in contexts
    assert (UNIT / contexts["contract"]).resolve() == CONTRACT
