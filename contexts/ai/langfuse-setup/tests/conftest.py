import itertools
import json
import re

import httpx
import pytest

from langfuse_setup.api import LangfuseApi
from langfuse_setup.settings import Settings

SECRET = "sk-lf-secret-value"


@pytest.fixture
def settings():
    return Settings(
        base_url="http://langfuse.test",
        public_key="pk-lf-public",
        secret_key=SECRET,
        gateway_url="http://gateway.test",
        llm_base_url="http://llm-fake:8099/v1",
    )


class FakeLangfuse:
    def __init__(self, healthy=True):
        self.healthy = healthy
        self.connections = {}
        self.evaluators = {}
        self.rules = {}
        self.datasets = {}
        self.items = {}
        self.experiments = []
        self.prompts = {}
        self.observations = []
        self.scores = []
        self.write_calls = []
        self.ids = itertools.count(1)

    def transport(self):
        return httpx.MockTransport(self.handle)

    def api(self, settings):
        return LangfuseApi(
            settings.base_url, settings.public_key, settings.secret_key, transport=self.transport()
        )

    def handle(self, request: httpx.Request) -> httpx.Response:
        path = request.url.path
        method = request.method
        if method != "GET":
            self.write_calls.append((method, path))
        if path == "/api/public/health":
            if not self.healthy:
                return httpx.Response(503, json={})
            return httpx.Response(200, json={"status": "OK", "version": "4.88.0"})
        body = json.loads(request.content) if request.content else None
        if path == "/api/public/llm-connections":
            if method == "PUT":
                self.connections[body["provider"]] = {
                    "id": f"c{next(self.ids)}",
                    "provider": body["provider"],
                    "adapter": body["adapter"],
                    "baseURL": body["baseURL"],
                    "customModels": body["customModels"],
                    "withDefaultModels": body["withDefaultModels"],
                    "displaySecretKey": "...ake",
                }
                return httpx.Response(200, json=self.connections[body["provider"]])
            return httpx.Response(
                200, json={"data": list(self.connections.values()), "meta": {"page": 1, "totalPages": 1}}
            )
        if path == "/api/public/v2/evaluators":
            if method == "POST":
                evaluator = {**body, "id": f"e{next(self.ids)}", "version": 1}
                self.evaluators[evaluator["id"]] = evaluator
                return httpx.Response(201, json=evaluator)
            return httpx.Response(200, json={"data": list(self.evaluators.values()), "meta": {}})
        m = re.fullmatch(r"/api/public/v2/evaluators/([\w-]+)", path)
        if m and method == "PATCH":
            current = self.evaluators[m.group(1)]
            current.update(body)
            current["version"] += 1
            return httpx.Response(200, json=current)
        if path == "/api/public/v2/evaluation-rules":
            if method == "POST":
                rule = {**body, "id": f"r{next(self.ids)}"}
                self.rules[rule["id"]] = rule
                return httpx.Response(201, json=rule)
            return httpx.Response(200, json={"data": list(self.rules.values()), "meta": {}})
        m = re.fullmatch(r"/api/public/v2/evaluation-rules/(\w+)", path)
        if m and method == "PATCH":
            self.rules[m.group(1)].update(body)
            return httpx.Response(200, json=self.rules[m.group(1)])
        if path == "/api/public/v2/datasets" and method == "POST":
            self.datasets[body["name"]] = body
            return httpx.Response(200, json=body)
        m = re.fullmatch(r"/api/public/v2/datasets/([\w-]+)", path)
        if m and method == "GET":
            if m.group(1) not in self.datasets:
                return httpx.Response(404, json={})
            return httpx.Response(200, json=self.datasets[m.group(1)])
        if path == "/api/public/dataset-items":
            if method == "POST":
                self.items[body["id"]] = body
                return httpx.Response(200, json=body)
            return httpx.Response(200, json={"data": list(self.items.values()), "meta": {"totalPages": 1}})
        if path == "/api/public/v2/prompts" and method == "POST":
            versions = self.prompts.setdefault(body["name"], [])
            for old in versions:
                old["labels"] = [x for x in old["labels"] if x not in body.get("labels", [])]
            created = {**body, "version": len(versions) + 1}
            versions.append(created)
            return httpx.Response(201, json=created)
        m = re.fullmatch(r"/api/public/v2/prompts/(.+)", path)
        if m and method == "GET":
            label = request.url.params.get("label")
            match = [v for v in self.prompts.get(m.group(1), []) if label in v["labels"]]
            if not match:
                return httpx.Response(404, json={"message": "Prompt not found"})
            return httpx.Response(200, json=match[-1])
        if path == "/api/public/experiments":
            if not request.url.params.get("fromStartTime"):
                return httpx.Response(400, json={"message": "fromStartTime is required"})
            name = request.url.params.get("name")
            data = [e for e in self.experiments if e["name"] == name]
            return httpx.Response(200, json={"data": data, "meta": {}})
        if path == "/api/public/v2/observations":
            session = request.url.params.get("sessionId")
            data = [o for o in self.observations if session is None or o.get("sessionId") == session]
            return httpx.Response(200, json={"data": data, "meta": {}})
        if path == "/api/public/v3/scores":
            return httpx.Response(200, json={"data": self.scores, "meta": {"limit": 100}})
        return httpx.Response(404, json={})
