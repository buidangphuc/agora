"""The settings that the code of a Go service requires, and those that its environment gives it (plans/context-deploy, A7)."""
import re

import yaml

GITOPS = "infra/gitops"
SDK_CONFIG = "packages/go/pkg/config/groups.go"
STRICT = ("staging", "stage", "prod", "production")
STRUCT = re.compile(r"(?ms)^type (\w+) struct \{\n(.*?)^\}")
FIELD = re.compile(r'`env:"([A-Z0-9_]+)([^"]*)"(?:\s+default:"([^"]*)")?')
KEPT_DEFAULTS = re.compile(r"^(UPSTREAM_\w+_ADDR|PROMETHEUS_URL|JAEGER_\w+_URL)$")


def go_settings(root, path):
    code, sdk = (root / path / "internal/config/config.go").read_text(), (root / SDK_CONFIG).read_text()
    structs = {name: (body, code) for name, body in STRUCT.findall(code)}
    structs.update({f"sdkconfig.{name}": (body, sdk) for name, body in STRUCT.findall(sdk)})
    fields, seen, todo = {}, set(), ["Settings"]
    while todo:
        name = todo.pop()
        if name in seen or name not in structs:
            continue
        seen.add(name)
        body, source = structs[name]
        for line in body.splitlines():
            field = FIELD.search(line)
            if field:
                key, options, default = field.groups()
                fields[key] = (default or "", options, source)
            else:
                todo += re.findall(r"^\s*(?:\w+\s+)?((?:sdkconfig\.)?[A-Z]\w*)\s*$", line.split("//")[0])
    return fields


def required_keys(root, path, strict):
    found = set()
    for key, (default, options, source) in go_settings(root, path).items():
        only_when = r'(?![^"\n]* when \w+=)' + ("" if strict else "(?! when ENV is)")
        named = re.search(rf'(?<!Getenv\()(?<!LookupEnv\()"{key}"[,)}}:]|{key} is required{only_when}', source)
        if "required" in options or key.startswith("UPSTREAM_") and KEPT_DEFAULTS.match(key) or named and not default:
            found.add(key)
    return found


def merged(old, new):
    both = {k: merged(old[k], new[k]) for k in old.keys() & new.keys() if isinstance(old[k], dict) and isinstance(new[k], dict)}
    return {**old, **new, **both}


def given(root, env, service):
    values = {}
    for name in (f"services/{service}.yaml", "envs/common.yaml", f"envs/{env}/values.yaml", f"envs/{env}/services/{service}.yaml"):
        values = merged(values, yaml.safe_load((root / GITOPS / name).read_text()) or {})
    plain = {**((values.get("global") or {}).get("env") or {}), **(values.get("env") or {})}
    secrets = values.get("secrets") or {}
    named = [*(secrets.get("keys") or []), *(secrets.get("extraKeys") or [])] if secrets.get("enabled") else []
    return {k: v for k, v in plain.items() if v is not None}, set(named)


def missing(root, path, env, service):
    plain, secret = given(root, env, service)
    strict = str(plain.get("ENV", "")).strip().lower() in STRICT
    return sorted(required_keys(root, path, strict) - {k for k, v in plain.items() if str(v).strip()} - secret)
