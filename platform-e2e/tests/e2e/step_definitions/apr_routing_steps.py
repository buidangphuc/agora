"""Routing, fallback and timeout steps (spec requirements: routing, bounded calls)."""

from __future__ import annotations

from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra
