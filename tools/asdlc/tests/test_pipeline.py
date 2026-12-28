import dataclasses
import shutil
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

sys.path.insert(0, str(Path(__file__).resolve().parent))
from test_deploy import PATHS, ROOT, bare, build_of, commits, edit, git, green, refused, release, save, state, steps, tags, turn, world  # noqa: E402, F401

import ci as ci_run  # noqa: E402
import deploy  # noqa: E402
import gitea  # noqa: E402
import pipeline  # noqa: E402

CI = {"audit": "contexts/audit/ci.yaml", "growth": "contexts/growth/ci.yaml", "edge": "edge/gateway/ci.yaml"}
WORKFLOWS = ROOT / ".gitea/workflows"
INPUTS = {entry for entry in pipeline.BORROWED if entry.startswith("units.yaml: ")}


def ci(root, name, text="checks: { go: default }\nenvironments: { dev: { deploy: auto } }\n"):
    (root / CI[name]).write_text(text)


@pytest.fixture
def repo(world, steps, monkeypatch):  # noqa: F811
    for name in CI:
        ci(world, name)
    (world / "infra/gitops/platform").mkdir()
    (world / "infra/gitops/platform/pg.yaml").write_text("a: 1\n")
    (world / "infra/gitops/platform/Chart.yaml").write_text("name: stores\n")
    (world / "infra/gitops/envs/common.yaml").write_text("a: 1\n")
    save(world)
    gitea.publish(world)
    monkeypatch.setattr(deploy, "running", lambda: True)
    monkeypatch.setattr(pipeline, "BORROWED", INPUTS)
    monkeypatch.setattr(pipeline, "PLATFORM_MODE", "auto")
    return world


def released(root, run):
    before = commits(root)
    run()
    return [s.removeprefix("dev: release ") for s in git(bare(root), "log", f"-{commits(root) - before}", "--reverse", "--format=%s").split("\n")
            if s.startswith("dev: release ")] if commits(root) > before else []


def auto(root):
    pipeline.build(root=root)
    return released(root, lambda: pipeline.auto("dev", root))


def test_the_ci_builds_what_a_merge_changed_and_deploys_nothing(repo, steps, capsys):  # noqa: F811
    before = commits(repo)
    pipeline.build(root=repo)
    assert sorted(steps["built"]) == ["audit", "gateway", "promotion", "referral"]
    edit(repo, "promotion", "2")
    (repo / "contexts/audit/audit/README.md").write_text("docs")
    (repo / "infra/gitops/envs/dev/services/gateway.yaml").write_text("env: { A: b }\n")
    save(repo)
    pipeline.build(root=repo)
    assert steps["built"][4:] == ["promotion"]
    capsys.readouterr()
    pipeline.build(root=repo)
    assert steps["built"][5:] == [] and "none is new" in capsys.readouterr().out
    pipeline.build("audit", root=repo)
    assert steps["built"][5:] == ["audit"]
    with pytest.raises(SystemExit, match="platform has nothing to build"):
        pipeline.build("platform", root=repo)
    assert (commits(repo), steps["waited"]) == (before, 0)


def test_a_red_context_keeps_its_last_build_and_stops_no_other(repo, steps, monkeypatch):  # noqa: F811
    auto(repo)
    kept = build_of(repo, "audit")
    edit(repo, "audit", "2")
    edit(repo, "promotion", "2")

    whole = ci_run.build

    def build(root, targets, *rest):
        if "audit" in targets:
            raise SystemExit("ci: build failed: audit")
        return whole(root, targets, *rest)

    with monkeypatch.context() as patch:
        patch.setattr(ci_run, "build", build)
        with pytest.raises(SystemExit, match="no green build: audit$"):
            pipeline.build(root=repo)
    assert build_of(repo, "audit") == kept
    assert released(repo, lambda: pipeline.auto("dev", repo)) == ["growth"]
    assert (tags(repo, "audit"), tags(repo, "growth")["promotion"]) == ({"audit": "sha-audit-1"}, "sha-promotion-2")
    refused(repo, "no green build of audit", deploy.deploy, "dev", ["audit"])
    assert auto(repo) == ["audit"]


def test_only_dev_is_released_by_itself_and_never_its_stores():
    for env, wanted in (("dev", "auto"), ("staging", "manual")):
        assert {pipeline.mode(ROOT, name, env) for name in pipeline.contexts(ROOT, env)} == {wanted}
        assert pipeline.mode(ROOT, deploy.PLATFORM, env) == "manual"


def test_only_changed_contexts_are_released(repo):
    assert auto(repo) == ["platform", "audit", "growth", "edge"]
    assert auto(repo) == []
    edit(repo, "promotion", "2")
    (repo / "infra/gitops/envs/dev/services/gateway.yaml").write_text("env: { A: b }\n")
    ci(repo, "audit", "environments:\n  dev: { deploy: auto }\n")
    (repo / "contexts/audit/audit/README.md").write_text("docs")
    save(repo)
    assert auto(repo) == ["growth", "edge"]
    ci(repo, "edge", "environments:\n  dev: { deploy: auto }\n")
    save(repo)
    assert auto(repo) == []
    (repo / "infra/gitops/platform/pg.yaml").write_text("a: 2\n")
    save(repo)
    assert auto(repo) == ["platform"]
    (repo / "infra/gitops/platform/Chart.yaml").write_text("name: other\n")
    save(repo)
    assert auto(repo) == ["platform"]
    (repo / "infra/gitops/envs/common.yaml").write_text("a: 2\n")
    save(repo)
    assert auto(repo) == ["audit", "growth", "edge"]


def test_an_automatic_run_has_one_e2e_for_the_contexts_it_released(repo, steps):  # noqa: F811
    auto(repo)
    assert [(env, docs) for env, docs, _, _ in steps["e2e"]] == [("dev", ["audit", "edge", "growth"])]
    edit(repo, "audit", "2")
    edit(repo, "promotion", "2")
    green(repo, "audit", "growth")
    steps["e2e"].clear()
    steps["fail"] = {steps["waited"] + 1: {"audit": "health Degraded"}}
    steps["red"] = ["test_a"]
    with pytest.raises(SystemExit, match="not released: audit; the e2e in dev is red: test_a; the release of growth stays in dev"):
        pipeline.auto("dev", repo)
    assert [docs for _, docs, _, _ in steps["e2e"]] == [["growth"]]
    assert (release(repo, "growth")["status"], tags(repo, "growth")["promotion"]) == ("healthy", "sha-promotion-2")


def test_what_others_depend_on_is_released_first(repo, monkeypatch):
    monkeypatch.setattr(pipeline, "FIRST", (deploy.PLATFORM, "growth", "audit"))
    assert auto(repo) == ["platform", "growth", "audit", "edge"]


def test_a_manual_context_waits_for_the_form(repo, monkeypatch, capsys):
    ci(repo, "growth", "environments: { dev: { deploy: manual } }\n")
    save(repo)
    assert auto(repo) == ["platform", "audit", "edge"]
    assert "growth waits for the form" in capsys.readouterr().out
    assert released(repo, lambda: deploy.deploy("dev", ["growth"], root=repo)) == ["growth"]
    monkeypatch.setattr(pipeline, "PLATFORM_MODE", "manual")
    (repo / "infra/gitops/platform/pg.yaml").write_text("a: 2\n")
    save(repo)
    assert auto(repo) == []
    assert "platform waits for the form" in capsys.readouterr().out


@pytest.mark.parametrize("how", ["rollback", "failure"])
def test_a_rolled_back_or_failed_context_waits_for_a_newer_change(repo, steps, how):  # noqa: F811
    auto(repo)
    edit(repo, "audit", "2")
    if how == "failure":
        green(repo, "audit")
        steps["fail"] = {steps["waited"] + 1: {"audit": "health Degraded"}}
        with pytest.raises(SystemExit, match="audit"):
            pipeline.auto("dev", repo)
    else:
        auto(repo)
        deploy.rollback("dev", ["audit"])
    assert tags(repo, "audit") == {"audit": "sha-audit-1"}
    edit(repo, "promotion", "2")
    assert auto(repo) == ["growth"]
    edit(repo, "audit", "3")
    assert auto(repo) == ["audit"]
    assert tags(repo, "audit") == {"audit": "sha-audit-3"}


def test_a_rollback_also_holds_a_change_that_was_not_released_yet(repo):
    auto(repo)
    edit(repo, "audit", "2")
    auto(repo)
    edit(repo, "audit", "3")
    deploy.rollback("dev", ["audit"], root=repo)
    assert auto(repo) == []
    assert tags(repo, "audit") == {"audit": "sha-audit-1"}
    edit(repo, "audit", "4")
    assert auto(repo) == ["audit"]


def test_an_interrupted_release_is_started_again(repo, monkeypatch):
    auto(repo)
    edit(repo, "audit", "2")
    green(repo, "audit")
    settle = deploy.settle

    def stopped(env, docs, timeout, on=True):
        raise KeyboardInterrupt

    monkeypatch.setattr(deploy, "settle", stopped)
    with pytest.raises(KeyboardInterrupt):
        pipeline.auto("dev", repo)
    assert release(repo, "audit")["status"] == "pending"
    monkeypatch.setattr(deploy, "settle", settle)
    pipeline.auto("dev", repo)
    assert (release(repo, "audit")["status"], tags(repo, "audit")) == ("healthy", {"audit": "sha-audit-2"})
    monkeypatch.setattr(deploy, "settle", stopped)
    with pytest.raises(KeyboardInterrupt):
        deploy.rollback("dev", ["audit"])
    monkeypatch.setattr(deploy, "settle", settle)
    assert auto(repo) == []
    assert tags(repo, "audit") == {"audit": "sha-audit-1"}


def test_a_version_that_is_not_from_main_is_replaced(repo):
    auto(repo)
    git(repo, "checkout", "-q", "-b", "trial")
    edit(repo, "audit", "trial")
    green(repo, "audit")
    deploy.deploy("dev", ["audit"], root=repo)
    git(repo, "checkout", "-q", "main")
    assert auto(repo) == ["audit"]
    assert tags(repo, "audit") == {"audit": "sha-audit-1"}


def test_an_automatic_run_leaves_an_environment_that_is_off_alone(repo, steps, capsys):  # noqa: F811
    auto(repo)
    edit(repo, "audit", "2")
    turn("false")
    waited = steps["waited"]
    assert auto(repo) == []
    assert "dev is off" in capsys.readouterr().out
    assert steps["waited"] == waited
    turn("true")
    assert auto(repo) == ["audit"]


@pytest.mark.parametrize("last", [False, True])
def test_an_automatic_run_does_not_switch_an_environment_on_again(repo, steps, monkeypatch, capsys, last):  # noqa: F811
    auto(repo)
    edit(repo, "audit", "2")
    if not last:
        edit(repo, "promotion", "2")
    asked = []

    def secrets(root, env):
        asked.append(env)
        turn("false")

    monkeypatch.setattr(deploy, "add_secrets", secrets)
    capsys.readouterr()
    assert auto(repo) == []
    out = capsys.readouterr().out
    assert "dev is off" in out and "switched on" not in out and "pipeline: done" not in out
    assert (state(repo), asked, tags(repo, "audit")) == ({"running": False}, ["dev"], {"audit": "sha-audit-1"})


def test_an_automatic_run_ends_when_the_environment_goes_off_between_two_contexts(repo, steps, monkeypatch):  # noqa: F811
    auto(repo)
    edit(repo, "audit", "2")
    edit(repo, "promotion", "2")
    release_one = deploy.deploy

    def then_off(*args, **kw):
        docs = release_one(*args, **kw)
        turn("false")
        return docs

    monkeypatch.setattr(deploy, "deploy", then_off)
    waited, tested = steps["waited"], len(steps["e2e"])
    assert auto(repo) == ["audit"]
    assert (state(repo), steps["waited"], len(steps["e2e"])) == ({"running": False}, waited + 1, tested)


def test_a_failure_before_the_environment_goes_off_is_still_an_error(repo, monkeypatch):
    auto(repo)
    edit(repo, "audit", "2")
    edit(repo, "promotion", "2")

    def secrets(root, env):
        turn("false")
        raise SystemExit("deploy: the secrets of dev are not complete")

    green(repo, "audit", "growth")
    monkeypatch.setattr(deploy, "add_secrets", secrets)
    with pytest.raises(SystemExit, match="not released: audit"):
        pipeline.auto("dev", repo)
    assert state(repo) == {"running": False}


def test_staging_is_never_released_automatically(repo):
    shutil.copytree(repo / "infra/gitops/envs/dev", repo / "infra/gitops/envs/staging")
    for name in CI:
        ci(repo, name, "environments: { dev: { deploy: auto }, staging: { deploy: manual } }\n")
    save(repo)
    assert pipeline.errors(repo) == []
    before = commits(repo)
    with pytest.raises(SystemExit, match="staging is released by the form only"):
        pipeline.auto("staging", repo)
    assert commits(repo) == before
    ci(repo, "growth", "environments: { dev: { deploy: auto }, staging: { deploy: auto } }\n")
    save(repo)
    (found,) = pipeline.errors(repo)
    assert "contexts/growth/ci.yaml" in found and "staging" in found and "manual" in found


def test_one_failing_context_does_not_stop_the_others(repo, steps):  # noqa: F811
    auto(repo)
    edit(repo, "audit", "2")
    edit(repo, "promotion", "2")
    green(repo, "audit", "growth")
    steps["fail"] = {steps["waited"] + 1: {"audit": "health Degraded"}}
    with pytest.raises(SystemExit, match="not released: audit"):
        pipeline.auto("dev", repo)
    assert tags(repo, "audit") == {"audit": "sha-audit-1"}
    assert tags(repo, "growth")["promotion"] == "sha-promotion-2"


def test_without_the_environment_nothing_is_released(repo, steps, monkeypatch, capsys):  # noqa: F811
    before = commits(repo)
    monkeypatch.setattr(deploy, "running", lambda: False)
    pipeline.auto("dev", repo)
    assert "dev does not run" in capsys.readouterr().out
    for args in (["dev", "audit"], ["dev", "audit", "--rollback"]):
        with pytest.raises(SystemExit, match="dev does not run"):
            deploy.main(args)
    assert (commits(repo), steps["runs"], steps["built"]) == (before, [], [])


@pytest.mark.parametrize("text,message", [
    (None, "is missing"),
    ("environments: { dev: { deploy: always } }", "always"),
    ("environments: { dev: { deploy: auto, tests: off } }", "tests"),
    ("environments: { dev: { deploy: auto } }\nskip: true", "skip"),
    ("environments: { dev: { deploy: auto }, prod: { deploy: auto } }", "prod"),
    ("environments: {}", "dev"),
    ("- a", "not a mapping"),
])
def test_a_wrong_ci_file_is_refused(repo, text, message):
    assert pipeline.errors(repo) == []
    if text is None:
        (repo / CI["growth"]).unlink()
    else:
        ci(repo, "growth", text)
    save(repo)
    found = pipeline.errors(repo)
    assert len(found) == 1 and "contexts/growth/ci.yaml" in found[0] and message in found[0]


def test_a_context_that_uses_another_context_is_refused(repo, monkeypatch):
    name = "contexts/growth/promotion/main.go"
    (repo / name).write_text('import "github.com/x/agora/contexts/growth/referral"\n// see contexts/audit/audit\n')
    save(repo)
    assert pipeline.errors(repo) == []
    (repo / name).write_text('import "github.com/x/agora/contexts/audit/audit/internal"\n')
    save(repo)
    assert pipeline.errors(repo) == [f"{name} uses contexts/audit; a context may use only its own folder and the shared inputs"]
    monkeypatch.setattr(pipeline, "BORROWED", INPUTS | {name})
    assert pipeline.errors(repo) == []
    (repo / name).write_text("1")
    save(repo)
    assert pipeline.errors(repo) == [f"{name} uses no other context any more; remove it from BORROWED"]
    monkeypatch.setattr(pipeline, "BORROWED", INPUTS)
    units = pipeline.ae.unit_map(repo)
    monkeypatch.setitem(units.inputs, "promotion", ["{audit}/"])
    assert pipeline.errors(repo) == ["units.yaml: inputs of promotion use contexts/audit; a context may use only its own folder and the shared inputs"]
    monkeypatch.setattr(pipeline, "BORROWED", INPUTS | {"units.yaml: promotion {audit}/"})
    assert pipeline.errors(repo) == []
    monkeypatch.setitem(units.inputs, "promotion", ["{audit}/internal/"])
    assert pipeline.errors(repo) == [
        "units.yaml: inputs of promotion use contexts/audit; a context may use only its own folder and the shared inputs",
        "units.yaml: promotion {audit}/ uses no other context any more; remove it from BORROWED",
    ]


def test_the_repository_passes_its_own_check():
    assert "tools/devenv/pipeline.py check" in (ROOT / "tools/asdlc/ci_local.sh").read_text()
    done = subprocess.run([sys.executable, "tools/devenv/pipeline.py", "check"], cwd=ROOT, capture_output=True, text=True)
    assert done.returncode == 0, done.stdout + done.stderr


def workflow(name):
    data = yaml.safe_load((WORKFLOWS / f"{name}.yaml").read_text())
    return data[True], data


def expected_contexts(units, root):
    named = {units.context(u) for u in units.units.values() if u.cluster == "chart" and units.context(u)}
    return named | {path.parent.name for path in root.glob("contexts/*/ci.yaml")}


def not_offered(expected, options):
    return sorted(expected - set(options))


def commands(job):
    return "\n".join(step["run"] for step in job["steps"])


def test_ci_and_deploy_never_share_a_runner_or_a_folder():
    folder, used = ".local/share/agora-ci/checkouts/${{ gitea.repository }}", {}
    for name in ("ci", "deploy", "rollback", "switch"):
        _, data = workflow(name)
        for job in data["jobs"].values():
            if job["runs-on"] == "clean":
                continue
            used.setdefault(job["runs-on"], set()).add(job.get("env", {}).get("CHECKOUT") or data["env"]["CHECKOUT"])
            assert ("deploy.py" in commands(job) or "pipeline.py auto" in commands(job)) == (job["runs-on"] == "mac-deploy")
            for step in job["steps"]:
                assert "tools/" not in step["run"] or step["run"].startswith('cd ~/"$CHECKOUT"\n')
    assert used == {"mac": {folder}, "mac-deploy": {f"{folder}-deploy"}}
    assert set(used) == {label for label, _ in gitea.RUNNERS.values()}


def test_a_merge_starts_the_ci():
    on, data = workflow("ci")
    assert on["push"] == {"branches": ["**"]}
    build, automatic = data["jobs"]["build"], data["jobs"]["automatic"]
    assert all("ref_name == 'main'" in job["if"] for job in (build, automatic)) and "!failure()" in build["if"]
    assert not [part for part in (data, build, automatic) if "concurrency" in part]
    assert build["env"]["CONTEXT"] == "${{ inputs.context }}" and 'pipeline.py ci "${CONTEXT:-changed}"' in commands(build)
    assert automatic["needs"] == "build" and "always()" in automatic["if"] and "pipeline.py auto dev" in commands(automatic)
    choice = on["workflow_dispatch"]["inputs"]["context"]
    built = {name for env in deploy.environments(ROOT) for name in pipeline.contexts(ROOT, env)}
    assert not_offered(expected_contexts(pipeline.ae.unit_map(ROOT), ROOT), choice["options"]) == []
    assert choice["options"][0] == choice["default"] == pipeline.CHANGED and set(choice["options"][1:]) == built


@pytest.mark.parametrize("name", ["deploy", "rollback", "switch"])
def test_a_form_is_one_job_that_nothing_cancels(name):
    on, data = workflow(name)
    assert list(on) == ["workflow_dispatch"]
    (job,) = data["jobs"].values()
    assert "concurrency" not in data and "concurrency" not in job
    assert "deploy.py" in commands(job) and ("--rollback" in commands(job)) == (name == "rollback")


@pytest.mark.parametrize("name", ["deploy", "rollback"])
def test_a_form_offers_exactly_the_contexts_of_the_environment(name):
    on, data = workflow(name)
    inputs = on["workflow_dispatch"]["inputs"]
    assert inputs["environment"]["options"] == deploy.environments(ROOT) == ["dev", "staging"]
    assert inputs["environment"]["default"] == "dev"
    assert not_offered(expected_contexts(pipeline.ae.unit_map(ROOT), ROOT), inputs["context"]["options"]) == []
    assert sorted(inputs["context"]["options"]) == sorted({"platform", *(c for env in deploy.environments(ROOT) for c in pipeline.contexts(ROOT, env))})
    assert {name: i["type"] for name, i in inputs.items()} == {"context": "choice", "further": "string", "environment": "choice"}
    assert not inputs["further"]["required"]
    run = data["jobs"]["release"]
    assert run["env"] == {"CONTEXT": "${{ inputs.context }}", "FURTHER": "${{ inputs.further }}", "ENVIRONMENT": "${{ inputs.environment }}"}
    assert "${{ inputs" not in commands(run)
    assert 'deploy.py "$ENVIRONMENT" "$CONTEXT" --further="$FURTHER"' in commands(run)


@pytest.mark.parametrize("name", ["ci", "deploy", "rollback"])
def test_a_context_that_a_form_does_not_offer_is_named(name, monkeypatch):
    on, _ = workflow(name)
    units = pipeline.ae.unit_map(ROOT)
    made_up = dataclasses.replace(units.units["audit"], id="made-up", path="contexts/made-up/made-up")
    monkeypatch.setitem(units.units, "made-up", made_up)
    options = on["workflow_dispatch"]["inputs"]["context"]["options"]
    assert not_offered(expected_contexts(units, ROOT), options) == ["made-up"]


def test_the_switch_form_offers_every_environment():
    on, data = workflow("switch")
    inputs = on["workflow_dispatch"]["inputs"]
    assert {name: (i["type"], i["required"], i["options"]) for name, i in inputs.items()} == {
        "environment": ("choice", True, deploy.environments(ROOT)), "state": ("choice", True, ["on", "off"])}
    run = data["jobs"]["switch"]
    assert run["env"] == {"ENVIRONMENT": "${{ inputs.environment }}", "STATE": "${{ inputs.state }}"}
    assert "${{ inputs" not in commands(run)
    assert 'deploy.py "$ENVIRONMENT" --running "$STATE"' in commands(run)
