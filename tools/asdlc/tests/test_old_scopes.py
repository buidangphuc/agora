import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]

OLD_NAME = re.compile(r"""(["'`])(admin|order\.admin|promotion\.admin)\1""")
SOURCE = re.compile(
    r"^(contexts/[^/]+/[^/]+/.*\.go"
    r"|edge/gateway/.*\.go"
    r"|packages/go/.*\.go"
    r"|contexts/ai/ai/app/.*\.py"
    r"|apps/[^/]+/src/.*\.(ts|tsx|js|mjs)"
    r"|packages/web/.*\.(ts|tsx|js|mjs))$"
)
NOT_SOURCE = re.compile(
    r"_test\.go$|\.(test|spec)\.|(^|/)(tests?|gen|_pb|node_modules|dist|scripts)/"
)
REST_OF_AI = (
    "contexts/ai/ai/app/api/",
    "contexts/ai/ai/app/modules/platform/identity/",
)
NOT_A_GATE = (
    ("contexts/identity/identity/internal/authz/scopes.go", r'RoleAdmin\s*=\s*"admin"'),
    ("contexts/shop/shop/internal/shop/rules.go", r'"admin":\s*true'),
    ("packages/web/session/src/", r'SessionApp\s*=.*|app:\s*"admin"|\.app === "admin"'),
    (
        "apps/admin/src/",
        r'\b(refusalText\(err|errorText\(err|reasonText\((key|"[^"]+")), "admin"\)',
    ),
    (
        "packages/web/contract/src/views/",
        r'"buyer" \| "seller" \| "admin" \| "shipping"',
    ),
    ("apps/", r'roles\.includes\("admin"\)|defineSession\("admin"\)'),
)
COMMENT = ("//", "#", "*", "/*")


def gates(root):
    listed = subprocess.run(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
        cwd=root,
        check=True,
        capture_output=True,
        text=True,
    ).stdout.split("\0")
    found = []
    for name in listed:
        if (
            not SOURCE.match(name)
            or NOT_SOURCE.search(name)
            or name.startswith(REST_OF_AI)
        ):
            continue
        path = root / name
        if not path.is_file():
            continue
        for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
            if line.strip().startswith(COMMENT):
                continue
            for prefix, allowed in NOT_A_GATE:
                if name.startswith(prefix):
                    line = re.sub(allowed, "", line)
            if OLD_NAME.search(line):
                found.append(f"{name}:{number}: {line.strip()}")
    return found


def test_no_gate_names_an_old_scope():
    assert gates(ROOT) == []


def test_a_planted_gate_is_found(tmp_path):
    subprocess.run(["git", "init", "-q"], cwd=tmp_path, check=True)
    planted = {
        "contexts/a/b/internal/rpc/h.go": 'package rpc\n\nvar _ = auth.RequireScopes(ctx, "admin")\n',
        "edge/gateway/internal/edge/p.go": 'package edge\nconst s = "order.admin"\n',
        "apps/admin/src/lib/gate.ts": 'export const ok = user.scopes.includes("promotion.admin");\n',
        "contexts/ai/ai/app/transport/grpc/scopes.py": 'ADMIN_SCOPE = "admin"\n',
        "contexts/ai/ai/app/api/v1/ai/router.py": 'require_scopes("admin")\n',
    }
    for name, text in planted.items():
        (tmp_path / name).parent.mkdir(parents=True, exist_ok=True)
        (tmp_path / name).write_text(text, encoding="utf-8")

    assert sorted(found.split(": ")[0] for found in gates(tmp_path)) == [
        "apps/admin/src/lib/gate.ts:1",
        "contexts/a/b/internal/rpc/h.go:3",
        "contexts/ai/ai/app/transport/grpc/scopes.py:1",
        "edge/gateway/internal/edge/p.go:2",
    ]
