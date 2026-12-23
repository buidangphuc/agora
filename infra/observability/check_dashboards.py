import argparse
import json
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
IDENTITY_COLUMNS = ("labeler_id", "user_id", "email", "trace_id")
INLINE_GUARD = "inline-guard"
AB_ARMS = "ab-arms"
L1_PASS_RATE = "l1-pass-rate"
L1_TOOLTIP_FIELDS = ("passed", "total")
GUARD_RANGE = "now-6h"
DEFAULT_RANGE = "now-30d"
MIN_REFRESH_SECONDS = 60
EVAL_DB = "eval-db"
EVAL_DB_MAX_CONNS = 5
EVAL_DB_TIMEOUT = 10
EVAL_DB_PASSWORD_REF = "$__env{GRAFANA_EVAL_DB_PASSWORD}"
UNITS = {"s": 1, "m": 60, "h": 3600, "d": 86400, "w": 604800}
IDENT = r'(?:"[^"]+"|[A-Za-z_][\w$]*)'
RELATION = re.compile(rf"\b(?:from|join)\s+({IDENT}(?:\s*\.\s*{IDENT})?)", re.IGNORECASE)


def datasource_uids(path):
    text = Path(path).read_text()
    return set(re.findall(r"^\s*(?:-\s*)?uid:\s*['\"]?([\w-]+)['\"]?\s*$", text, re.MULTILINE))


def eval_db_settings(path):
    blocks = []
    for line in Path(path).read_text().splitlines():
        if re.match(r"^\s*-\s", line):
            blocks.append([])
        if blocks:
            blocks[-1].append(line)
    for block in blocks:
        text = "\n".join(block)
        if re.search(rf"^\s*(?:-\s*)?uid:\s*['\"]?{EVAL_DB}['\"]?\s*$", text, re.MULTILINE):
            return parse_block(block)
    return None


def parse_block(block):
    values = {}
    stack = []
    for line in block:
        match = re.match(r"^(\s*)(?:-\s+)?([\w]+):\s*(.*?)\s*$", line)
        if not match:
            continue
        indent = len(match.group(1))
        while stack and stack[-1][0] >= indent:
            stack.pop()
        key, value = match.group(2), match.group(3)
        if value == "":
            stack.append((indent, key))
            continue
        path = ".".join([k for _, k in stack] + [key])
        values[path] = value.strip("'\"")
    return values


def check_eval_db(settings, errors):
    if settings is None:
        return
    if settings.get("jsonData.maxOpenConns") != str(EVAL_DB_MAX_CONNS):
        errors.append(f"datasource {EVAL_DB}: jsonData.maxOpenConns must be {EVAL_DB_MAX_CONNS}")
    if settings.get("jsonData.timeout") != str(EVAL_DB_TIMEOUT):
        errors.append(f"datasource {EVAL_DB}: jsonData.timeout must be {EVAL_DB_TIMEOUT}")
    if "password" in settings:
        errors.append(f"datasource {EVAL_DB}: password must live under secureJsonData")
    if settings.get("secureJsonData.password") != EVAL_DB_PASSWORD_REF:
        errors.append(f"datasource {EVAL_DB}: secureJsonData.password must be {EVAL_DB_PASSWORD_REF}")


def refresh_seconds(value):
    if not isinstance(value, str):
        return None
    match = re.fullmatch(r"(\d+)([smhdw])", value.strip())
    if not match:
        return None
    return int(match.group(1)) * UNITS[match.group(2)]


def walk_panels(panels):
    for panel in panels or []:
        if not isinstance(panel, dict):
            continue
        yield panel
        yield from walk_panels(panel.get("panels"))


def ds_ref(node):
    ref = node.get("datasource") if isinstance(node, dict) else None
    if isinstance(ref, dict):
        return ref.get("uid"), ref.get("type")
    return None, None


def is_prometheus(uid, kind):
    return kind == "prometheus" or uid == "prometheus"


def check_panel(dash_uid, panel, known, errors):
    title = panel.get("title", "<untitled>")
    where = f"{dash_uid} / {title}"
    refs = [ds_ref(panel)] + [ds_ref(t) for t in panel.get("targets", []) if isinstance(t, dict)]
    for uid, kind in refs:
        if uid is not None and uid not in known:
            errors.append(f"{where}: unknown datasource uid '{uid}'")
        if dash_uid == AB_ARMS and is_prometheus(uid, kind):
            errors.append(f"{where}: ab-arms panels must read the eval_dash view, not Prometheus")
    for target in panel.get("targets", []):
        if not isinstance(target, dict):
            continue
        sql = target.get("rawSql")
        if sql is None:
            continue
        for relation in RELATION.findall(sql):
            parts = [p.strip().strip('"') for p in relation.split(".")]
            if len(parts) != 2 or parts[0].lower() != "eval_dash":
                errors.append(f"{where}: query reads '{relation}' outside the eval_dash views")
        if "$__timeFilter" not in sql:
            errors.append(f"{where}: query has no $__timeFilter")
    scanned = [t.get("rawSql", "") for t in panel.get("targets", []) if isinstance(t, dict)]
    for key in ("transformations", "fieldConfig", "targets"):
        if key in panel:
            scanned.append(json.dumps(panel[key]))
    blob = "\n".join(scanned)
    for column in IDENTITY_COLUMNS:
        if re.search(rf"(?<![\w]){column}(?![\w])", blob):
            errors.append(f"{where}: identity column '{column}' is not allowed")


def check_l1_tooltip(body, errors):
    panels = body.get("panels") or []
    first = panels[0] if panels and isinstance(panels[0], dict) else {}
    options = first.get("options") if isinstance(first.get("options"), dict) else {}
    tooltip = options.get("tooltip") if isinstance(options.get("tooltip"), dict) else {}
    fields = tooltip.get("fields") if isinstance(tooltip.get("fields"), list) else []
    missing = [f for f in L1_TOOLTIP_FIELDS if f not in fields]
    if missing:
        errors.append(f"{L1_PASS_RATE}: panel tooltip must list fields {', '.join(missing)}")


def check_dashboard(path, body, known, errors):
    uid = body["uid"]
    before = len(errors)
    for panel in walk_panels(body.get("panels")):
        check_panel(uid, panel, known, errors)
    if uid == L1_PASS_RATE:
        check_l1_tooltip(body, errors)
    expected = GUARD_RANGE if uid == INLINE_GUARD else DEFAULT_RANGE
    time = body.get("time")
    if not isinstance(time, dict) or time.get("from") != expected:
        errors.append(f"{uid}: default time range must start at {expected}")
    seconds = refresh_seconds(body.get("refresh"))
    if seconds is None or seconds < MIN_REFRESH_SECONDS:
        errors.append(f"{uid}: refresh must be at least 1m")
    return len(errors) == before


def main(argv=None):
    parser = argparse.ArgumentParser()
    parser.add_argument("--dashboards", default=str(HERE / "grafana" / "provisioning" / "dashboards" / "llm-eval"))
    parser.add_argument("--datasources", default=str(HERE / "grafana" / "provisioning" / "datasources" / "datasources.yml"))
    args = parser.parse_args(argv)
    errors = []
    known = datasource_uids(args.datasources)
    check_eval_db(eval_db_settings(args.datasources), errors)
    seen = {}
    loaded = []
    for path in sorted(Path(args.dashboards).glob("*.json")):
        try:
            body = json.loads(path.read_text())
        except ValueError as exc:
            errors.append(f"{path.name}: invalid JSON ({exc})")
            continue
        if not isinstance(body, dict) or not body.get("uid"):
            errors.append(f"{path.name}: dashboard has no uid")
            continue
        seen.setdefault(body["uid"], []).append(path.name)
        loaded.append((path, body))
    for uid, names in seen.items():
        if len(names) > 1:
            errors.append(f"duplicate uid '{uid}' in {', '.join(names)}")
    for path, body in loaded:
        check_dashboard(path, body, known, errors)
    for error in errors:
        print(f"FAIL {error}", file=sys.stderr)
    if errors:
        return 1
    print(f"OK {len(loaded)} dashboards")
    return 0


if __name__ == "__main__":
    sys.exit(main())
