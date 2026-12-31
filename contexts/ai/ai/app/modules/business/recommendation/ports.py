from collections.abc import Sequence
from dataclasses import dataclass
from typing import Any, Protocol

from app.core.arm_status import ArmStatus
from app.modules.business.recommendation.placements import RankingModel
from app.modules.business.recommendation.schemas import Candidate


class CandidateSource(Protocol):
    async def similar(
        self, seed_listing_id: str, *, top_k: int, generation: str | None
    ) -> list[Candidate]:
        """Candidates near the seed listing's vector, within the request's time budget.

        Empty when the seed has no vector, the budget is spent or the backend fails.
        """
        ...

    async def similar_batch(
        self, listing_ids: Sequence[str], *, top_k: int, generation: str | None
    ) -> dict[str, list[Candidate]]:
        """Neighbours of each listing, one entry per requested id, in one round trip.

        An unknown id, a failure or a spent budget yields an empty list for that id.
        Never raises."""
        ...

    async def categories(
        self, listing_ids: Sequence[str], *, generation: str | None
    ) -> dict[str, str]:
        """Category id by listing id; listings without a category are absent. Never raises."""
        ...

    async def ready(self, generation: str | None) -> bool:
        """Whether the backend matches the contract of the producers."""
        ...


class ServingCache(Protocol):
    """The producers' precomputed lists of one serving generation. Reads fail open: an
    unreadable or malformed value is a miss (an empty list or ``None``). An unreadable serving
    pointer keeps the last known generation."""

    @property
    def generation_stale(self) -> bool:
        """Whether the last pointer read failed."""
        ...

    async def serving_generation(self) -> str | None: ...

    async def user_candidates(
        self, user_id: str, generation: str | None
    ) -> list[Candidate]: ...

    async def popular_candidates(self, generation: str | None) -> list[Candidate]: ...

    async def model_version(self, generation: str | None) -> str | None: ...

    async def ranker_artifact(self, generation: str) -> str | None: ...


class FeatureStore(Protocol):
    async def item_features(
        self, listing_ids: Sequence[str]
    ) -> dict[str, dict[str, Any]]:
        """Online feature rows by listing id; items without a row are absent. Never raises."""
        ...


class NearlineSignals(Protocol):
    async def debiased_ctrs(self, listing_ids: Sequence[str]) -> dict[str, float]:
        """Position-debiased CTR by listing id; items with no usable data are absent.
        Never raises, and returns within its own time budget."""
        ...


@dataclass(frozen=True, slots=True)
class StockEntry:
    listing_id: str
    stock: int | None


class StockLookupError(Exception):
    pass


class StockLookup(Protocol):
    async def lookup(
        self, listing_ids: Sequence[str], *, timeout_s: float
    ) -> list[StockEntry]: ...


@dataclass(frozen=True, slots=True)
class Assignment:
    variant: str | None
    ranking_model: RankingModel | None
    status: ArmStatus


class ExperimentAssigner(Protocol):
    async def assign(self, flag: str | None, entity_id: str | None) -> Assignment:
        """The arm of the entity for the flag. Never raises; any failure is unassigned."""
        ...
