"""RecommendationService: the multi-placement serving pipeline with a fallback ladder (ADR-0012).

A placement (``placements.yaml``) names its candidate ladder and ranking. The ladder is walked
step by step until a step yields candidates that rank to at least one item; the popular list is
the floor. Dependencies fail open inside their adapters; any other failure takes the one fallback
path, the serving generation's popular list.
"""

import asyncio
import time
from collections.abc import Callable
from dataclasses import dataclass

from loguru import logger

from app.core.arm_status import ArmStatus
from app.core.errors import ServiceUnavailableError
from app.modules.business.recommendation.placements import (
    Placement,
    Placements,
    Strategy,
)
from app.modules.business.recommendation.ports import (
    Assignment,
    CandidateSource,
    ExperimentAssigner,
    FeatureStore,
    NearlineSignals,
    ServingCache,
    StockLookup,
    StockLookupError,
)
from app.modules.business.recommendation.ranking.artifact import TrainedRankerLoader
from app.modules.business.recommendation.ranking.boost import apply_online_features
from app.modules.business.recommendation.ranking.linear import (
    rank_by_fixed_weights,
    rank_by_similarity,
)
from app.modules.business.recommendation.schemas import (
    SERVING_FALLBACK,
    Candidate,
    RecommendationQuery,
    RecommendationResult,
    RecommendedItem,
)
from app.modules.business.recommendation.stock import RequestStock

_RECHECK_S = 30.0


@dataclass(slots=True)
class _Served:
    tier: str = ""
    ranker: str = "similarity"


def _without_stock_filter(placement: Placement) -> Placement:
    return placement.model_copy(
        update={
            "filters": placement.filters.model_copy(update={"in_stock_only": False})
        }
    )


class RecommendationService:
    def __init__(
        self,
        *,
        source: CandidateSource,
        cache: ServingCache,
        placements: Placements,
        popularity_store: FeatureStore | None,
        attribute_store: FeatureStore | None,
        nearline: NearlineSignals | None,
        ranker_loader: TrainedRankerLoader,
        candidate_top_k: int,
        result_top_k: int,
        model_version: str,
        stock_lookup: StockLookup | None = None,
        retrieve_timeout_s: float = 0.015,
        clock: Callable[[], float] = time.monotonic,
        recheck_s: float = _RECHECK_S,
        assigner: ExperimentAssigner | None = None,
    ) -> None:
        self._source = source
        self._cache = cache
        self._placements = placements
        self._popularity_store = popularity_store
        self._attribute_store = attribute_store
        self._nearline = nearline
        self._ranker_loader = ranker_loader
        self._candidate_top_k = candidate_top_k
        self._result_top_k = result_top_k
        self._model_version = model_version
        self._stock_lookup = stock_lookup
        self._retrieve_timeout_s = retrieve_timeout_s
        self._clock = clock
        self._recheck_s = recheck_s
        self._assigner = assigner
        self._ready = False
        self._checked_at: float | None = None

    async def check_ready(self) -> bool:
        """Whether the candidate source matches the producers' contract.

        A pass is final. A failure is retried, at most every ``recheck_s``: the training job may
        create the collection, or the backend come back, after this service started.
        """
        if self._ready:
            return True
        now = self._clock()
        if self._checked_at is not None and now - self._checked_at < self._recheck_s:
            return False
        self._checked_at = now
        self._ready = await self._source.ready(await self._cache.serving_generation())
        return self._ready

    async def recommend(self, query: RecommendationQuery) -> RecommendationResult:
        """Serve a request. Only a failed contract check (a deployment error, not a runtime
        hiccup) raises ``ServiceUnavailableError``."""
        placement_id = self._placement_id(query)
        placement = self._placements.get(placement_id)
        assignment_task = self._start_assignment(query, placement)
        try:
            if not await self.check_ready():
                raise ServiceUnavailableError(
                    "recommendation collection contract mismatch"
                )
            # Fix the serving generation once: the Redis lists and the Qdrant collection of this
            # request must come from the same generation even if the pointer moves mid-request.
            generation = await self._cache.serving_generation()
            assignment = await assignment_task
        finally:
            if not assignment_task.done():
                assignment_task.cancel()
        arm = _arm_name(placement, assignment)
        override = assignment.ranking_model
        if override is not None:
            placement = placement.model_copy(
                update={
                    "ranking": placement.ranking.model_copy(update={"model": override})
                }
            )
        limit = query.limit or placement.result_limit or self._result_top_k
        stock = RequestStock(self._stock_lookup, self._retrieve_timeout_s)
        served = _Served()
        try:
            result = await self._serve(
                query, placement_id, placement, limit, generation, stock, served
            )
        except Exception as exc:
            logger.warning("recs.recommend.failed err={}", exc)
            served = _Served(tier=SERVING_FALLBACK)
            result = await self._popular_result(
                query,
                placement_id,
                placement,
                limit,
                generation,
                SERVING_FALLBACK,
                stock,
                served,
            )
        return result.model_copy(
            update={"tier": served.tier, "ranker": served.ranker, "arm": arm}
        )

    def _start_assignment(
        self, query: RecommendationQuery, placement: Placement
    ) -> "asyncio.Task[Assignment]":
        flag = placement.experiment.flag if placement.experiment else None
        entity = query.user_id or query.anonymous_id
        if self._assigner is None or flag is None:
            return asyncio.ensure_future(_no_assignment())
        return asyncio.ensure_future(self._assigner.assign(flag, entity))

    @staticmethod
    def _placement_id(query: RecommendationQuery) -> str:
        if query.placement_id:
            return query.placement_id
        return (
            "similar_items"
            if query.seed_listing_id and not query.user_id
            else "home_feed"
        )

    async def _serve(
        self,
        query: RecommendationQuery,
        placement_id: str,
        placement: Placement,
        limit: int,
        generation: str | None,
        stock: RequestStock,
        served: _Served,
    ) -> RecommendationResult:
        model_version = self._model_version
        if model_version == SERVING_FALLBACK:
            model_version = await self._cache.model_version(generation) or model_version

        for step in placement.candidate_ladder:
            candidates = await self._candidates(step.strategy, query, generation)
            if len(candidates) < step.min_candidates:
                continue
            served.tier = (
                "popular" if step.strategy == "global_popular" else step.strategy
            )
            try:
                items = await self._rank(
                    candidates, query, placement, limit, generation, stock, served
                )
            except StockLookupError:
                return RecommendationResult(
                    items=[], model_version=model_version, placement_id=placement_id
                )
            if items:
                return RecommendationResult(
                    items=items, model_version=model_version, placement_id=placement_id
                )
        served.tier = (
            SERVING_FALLBACK if model_version == SERVING_FALLBACK else "popular"
        )
        result = await self._popular_result(
            query,
            placement_id,
            placement,
            limit,
            generation,
            model_version,
            stock,
            served,
        )
        if (
            not result.items
            and model_version == generation
            and self._cache.generation_stale
        ):
            served.tier = SERVING_FALLBACK
            return result.model_copy(update={"model_version": SERVING_FALLBACK})
        return result

    async def _candidates(
        self, strategy: Strategy, query: RecommendationQuery, generation: str | None
    ) -> list[Candidate]:
        match strategy:
            case "user_precomputed":
                if not query.user_id:
                    return []
                return await self._cache.user_candidates(query.user_id, generation)
            case "seed_vector_similarity":
                if not query.seed_listing_id:
                    return []
                return await self._source.similar(
                    query.seed_listing_id,
                    top_k=self._candidate_top_k,
                    generation=generation,
                )
            case "global_popular":
                return await self._cache.popular_candidates(generation)
            case "category_popular":
                return await self._category_popular(query, generation)
            case "cart_cross_similarity":
                return await self._cart_cross_similarity(query, generation)

    async def _category_popular(
        self, query: RecommendationQuery, generation: str | None
    ) -> list[Candidate]:
        categories: set[str] = set()
        if query.seed_listing_id:
            found = await self._source.categories(
                [query.seed_listing_id], generation=generation
            )
            categories = set(found.values())
        if not categories and query.context_listing_ids:
            found = await self._source.categories(
                list(query.context_listing_ids), generation=generation
            )
            categories = set(found.values())
        if not categories:
            return []
        popular = await self._cache.popular_candidates(generation)
        return [c for c in popular if c.category_id in categories]

    async def _cart_cross_similarity(
        self, query: RecommendationQuery, generation: str | None
    ) -> list[Candidate]:
        batch = await self._source.similar_batch(
            list(query.context_listing_ids),
            top_k=self._candidate_top_k,
            generation=generation,
        )
        lists = batch.values()
        best: dict[str, Candidate] = {}
        for candidates in lists:
            for cand in candidates:
                prior = best.get(cand.listing_id)
                if prior is None or cand.score > prior.score:
                    best[cand.listing_id] = cand
        return list(best.values())

    async def _rank(
        self,
        candidates: list[Candidate],
        query: RecommendationQuery,
        placement: Placement,
        limit: int,
        generation: str | None,
        stock: RequestStock,
        served: _Served,
    ) -> list[RecommendedItem]:
        if placement.filters.in_stock_only:
            ranked = await self._rank_all(
                candidates, query, placement, generation, served
            )
            return await stock.confirm(ranked, limit)
        return await self._rank_all(
            candidates, query, placement, generation, served, limit
        )

    async def _rank_all(
        self,
        candidates: list[Candidate],
        query: RecommendationQuery,
        placement: Placement,
        generation: str | None,
        served: _Served,
        limit: int = 0,
    ) -> list[RecommendedItem]:
        placement = _without_stock_filter(placement)
        seed = query.seed_listing_id
        cart = query.context_listing_ids
        ids = [c.listing_id for c in candidates if c.listing_id]
        features = {}
        if placement.ranking.use_featurestore and self._popularity_store is not None:
            features = await self._popularity_store.item_features(ids)
        # With online features the ranker returns every candidate and the boost cuts to
        # ``limit`` afterwards.
        rank_limit = 0 if features else limit

        if placement.ranking.model == "gbdt":
            nearline = await self._nearline_ctrs(ids)
            trained = await self._ranker_loader.get(generation)
            served.ranker = "fixed_weights"
            if trained is not None and features:
                served.ranker = "gbdt"
                attributes = (
                    await self._attribute_store.item_features(list(set(ids)))
                    if self._attribute_store is not None
                    else {}
                )
                return trained.rank_candidates(
                    candidates,
                    seed,
                    features,
                    attributes,
                    nearline,
                    limit,
                    filters=placement.filters,
                    cart_listing_ids=cart,
                )
            ranked = rank_by_fixed_weights(
                candidates,
                seed,
                features,
                nearline,
                rank_limit,
                filters=placement.filters,
                cart_listing_ids=cart,
            )
        else:
            served.ranker = "similarity"
            ranked = rank_by_similarity(
                candidates,
                seed,
                rank_limit,
                filters=placement.filters,
                cart_listing_ids=cart,
            )
        return apply_online_features(ranked, features, limit)

    async def _nearline_ctrs(self, ids: list[str]) -> dict[str, float]:
        if self._nearline is None:
            return {}
        return await self._nearline.debiased_ctrs(list(set(ids)))

    async def _popular_result(
        self,
        query: RecommendationQuery,
        placement_id: str,
        placement: Placement,
        limit: int,
        generation: str | None,
        model_version: str,
        stock: RequestStock,
        served: _Served,
    ) -> RecommendationResult:
        """The popular list in retrieval order: the floor of the ladder and the fallback."""
        served.ranker = "similarity"
        popular = await self._cache.popular_candidates(generation)
        in_stock_only = placement.filters.in_stock_only
        items = rank_by_similarity(
            popular,
            query.seed_listing_id,
            0 if in_stock_only else limit,
            filters=_without_stock_filter(placement).filters,
            cart_listing_ids=query.context_listing_ids,
        )
        if in_stock_only:
            try:
                items = await stock.confirm(items, limit)
            except StockLookupError:
                items = []
        return RecommendationResult(
            items=items,
            model_version=model_version,
            placement_id=placement_id,
            fallback=True,
        )


async def _no_assignment() -> Assignment:
    return Assignment(None, None, ArmStatus.NONE)


def _arm_name(placement: Placement, assignment: Assignment) -> str:
    if placement.experiment is None or assignment.status == ArmStatus.NONE:
        return "none"
    return f"{placement.experiment.flag}:{assignment.variant or 'unassigned'}"
