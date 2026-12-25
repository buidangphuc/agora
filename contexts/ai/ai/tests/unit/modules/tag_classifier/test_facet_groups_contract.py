import json
from pathlib import Path

from app.modules.business.tag_classifier.schemas import FacetGroup

SHARED = Path(__file__).parents[7] / "contracts/testdata/facet-groups.json"


def test_the_facet_groups_are_the_list_the_buyer_app_names() -> None:
    assert sorted(group.value for group in FacetGroup) == json.loads(SHARED.read_text())
