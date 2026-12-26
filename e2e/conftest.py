"""Root conftest: ensure the project root is importable as the top-level package root.

Lets `import src...`, `import config...`, and `import tests...` resolve regardless
of pytest's import mode or where it is invoked from.
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))


def pytest_collection_modifyitems(config, items):  # noqa: ANN001
    """Leave the operations suite out unless `-m` names it: its scenarios stop and reconfigure services."""
    if re.search(r"(?<!not )\bops\b", config.option.markexpr):
        return
    left_out = [item for item in items if item.get_closest_marker("ops")]
    if left_out:
        config.hook.pytest_deselected(items=left_out)
        items[:] = [item for item in items if item not in left_out]
