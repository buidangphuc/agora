"""Root conftest: ensure the project root is importable as the top-level package root.

Lets `import src...`, `import config...`, and `import tests...` resolve regardless
of pytest's import mode or where it is invoked from.
"""

import sys
from pathlib import Path

import pytest
from _pytest.mark import MarkMatcher
from _pytest.mark.expression import Expression

ROOT = Path(__file__).resolve().parent
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))


def _only_ops_selects(item, markexpr):  # noqa: ANN001
    others = (mark for mark in item.iter_markers() if mark.name != "ops")
    matcher = MarkMatcher.from_markers(others)
    return bool(markexpr) and not Expression.compile(markexpr).evaluate(matcher)


@pytest.hookimpl(trylast=True)
def pytest_collection_modifyitems(config, items):  # noqa: ANN001
    """Leave out the operations suite, which stops and reconfigures services.

    A scenario of it stays only when its marker `ops` is the reason that `-m` selects it.
    """
    markexpr = config.option.markexpr
    left_out = [
        i for i in items if i.get_closest_marker("ops") and not _only_ops_selects(i, markexpr)
    ]
    if left_out:
        config.hook.pytest_deselected(items=left_out)
        items[:] = [item for item in items if item not in left_out]
