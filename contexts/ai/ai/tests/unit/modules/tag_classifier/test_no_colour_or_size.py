import pytest

from app.modules.business.tag_classifier.schemas import (
    ClassifySkuHierarchyRequest,
    ClassifyTagsRequest,
    FacetGroup,
    ListTagsRequest,
    SkuVariantInput,
)
from app.modules.business.tag_classifier.service import TagClassifierService

CLOSED = {"color", "size"}


@pytest.mark.parametrize(
    "words",
    [
        "Đèn bàn trang trí",
        "Son dưỡng trang điểm",
        "Cáp sạc 2 m",
        "Bình nước 1.5 L",
        "Men's watch",
        "Giao từ 2 đến 3 ngày",
        "Áo đen size L",
        "Xanh Navy / Size XL",
        "Titan Tự Nhiên",
    ],
)
def test_words_never_give_a_colour_or_a_size(words: str):
    service = TagClassifierService(store=None)
    listing = service.classify_tags(ClassifyTagsRequest(title=words, top_k=30))
    variant = service.classify_sku_hierarchy(
        ClassifySkuHierarchyRequest(
            spu_title="Sản phẩm", variants=[SkuVariantInput(name=words)]
        )
    )

    assert CLOSED.isdisjoint(listing.suggested_facet_filters)
    assert CLOSED.isdisjoint(variant.spu_facet_filters)
    assert CLOSED.isdisjoint(variant.sku_results[0].variant_facets)


def test_the_taxonomy_has_no_colour_or_size():
    tags = TagClassifierService(store=None).list_tags(ListTagsRequest()).tags

    assert CLOSED.isdisjoint(group.value for group in FacetGroup)
    assert CLOSED.isdisjoint(tag.facet_group.value for tag in tags)


def test_a_variant_keeps_its_other_groups():
    result = TagClassifierService(store=None).classify_sku_hierarchy(
        ClassifySkuHierarchyRequest(
            spu_title="Điện thoại",
            variants=[SkuVariantInput(name="Đen / 256GB", sku_code="X-65W")],
        )
    )

    assert result.sku_results[0].variant_facets == {
        "capacity": "256gb",
        "power": "sac-nhanh-65w-gan",
    }
