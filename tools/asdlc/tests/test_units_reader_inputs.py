import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)


@pytest.mark.parametrize(("path", "readers"), [
    ("{modelserve}/tests/golden/search_client.json", {"modelserve", "search"}),
    ("{ai}/app/modules/business/recommendation/contract/features.py", {"ai", "recsys"}),
    ("{analytics}/internal/export/testdata/export_schemas.json", {"analytics", "forecast"}),
    ("{compose}/infra.yaml", {"ai", "recsys"}),
    ("units.yaml", {"gateway"}),
])
def test_a_changed_contract_file_selects_every_unit_whose_tests_read_it(path, readers):
    changed = REAL.expand(path)
    assert (ROOT / changed).is_file()
    assert readers <= {u.final_id for u in REAL.affected([changed])}
