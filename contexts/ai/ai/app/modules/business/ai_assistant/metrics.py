from collections import defaultdict
from typing import Final

_BUCKETS: Final = (0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 10.0, 30.0)

_counters: dict[str, dict[tuple[tuple[str, str], ...], float]] = defaultdict(dict)
_histograms: dict[str, dict[tuple[tuple[str, str], ...], list[float]]] = defaultdict(
    dict
)

_HELP: Final = {
    "eval_guard_decisions_total": "Answer guard decisions",
    "eval_guard_skipped_total": "Flag checks skipped because the pending set is full",
    "eval_assistant_replies_total": "Assistant replies per experiment arm",
    "eval_guard_duration_seconds": "Judge call latency",
    "eval_guard_regenerate_duration_seconds": "Regeneration latency",
}


def _key(labels: dict[str, str]) -> tuple[tuple[str, str], ...]:
    return tuple(sorted(labels.items()))


def _inc(name: str, **labels: str) -> None:
    series = _counters[name]
    key = _key(labels)
    series[key] = series.get(key, 0.0) + 1.0


def _observe(name: str, seconds: float, **labels: str) -> None:
    series = _histograms[name]
    key = _key(labels)
    state = series.setdefault(key, [0.0] * (len(_BUCKETS) + 2))
    for i, bound in enumerate(_BUCKETS):
        if seconds <= bound:
            state[i] += 1
    state[len(_BUCKETS)] += seconds
    state[len(_BUCKETS) + 1] += 1


def record_decision(feature: str, mode: str, outcome: str) -> None:
    _inc("eval_guard_decisions_total", feature=feature, mode=mode, outcome=outcome)


def record_skipped(feature: str) -> None:
    _inc("eval_guard_skipped_total", feature=feature)


def record_reply(arm: str) -> None:
    _inc("eval_assistant_replies_total", arm=arm)


def observe_judge(feature: str, mode: str, seconds: float) -> None:
    _observe("eval_guard_duration_seconds", seconds, feature=feature, mode=mode)


def observe_regenerate(feature: str, mode: str, seconds: float) -> None:
    _observe(
        "eval_guard_regenerate_duration_seconds", seconds, feature=feature, mode=mode
    )


def reset() -> None:
    _counters.clear()
    _histograms.clear()


def _fmt(labels: tuple[tuple[str, str], ...], extra: str = "") -> str:
    parts = [f'{k}="{v}"' for k, v in labels]
    if extra:
        parts.append(extra)
    return "{" + ",".join(parts) + "}" if parts else ""


def render() -> str:
    lines: list[str] = []
    for name, series in _counters.items():
        lines.append(f"# HELP {name} {_HELP[name]}")
        lines.append(f"# TYPE {name} counter")
        for labels, value in series.items():
            lines.append(f"{name}{_fmt(labels)} {value}")
    for name, series in _histograms.items():
        lines.append(f"# HELP {name} {_HELP[name]}")
        lines.append(f"# TYPE {name} histogram")
        for labels, state in series.items():
            for i, bound in enumerate(_BUCKETS):
                lines.append(f"{name}_bucket{_fmt(labels, f'le="{bound}"')} {state[i]}")
            count = state[len(_BUCKETS) + 1]
            lines.append(f"{name}_bucket{_fmt(labels, 'le="+Inf"')} {count}")
            lines.append(f"{name}_sum{_fmt(labels)} {state[len(_BUCKETS)]}")
            lines.append(f"{name}_count{_fmt(labels)} {count}")
    return "\n".join(lines) + "\n"
