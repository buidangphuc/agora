# ruff: noqa: F401, F811
import json
import sys
import urllib.error
from pathlib import Path

import pytest
import yaml

sys.path[:0] = [str(Path(__file__).resolve().parent), str(Path(__file__).resolve().parents[3] / "tools/devenv")]
import agora_env as ae
import deploy
import gitea
import old_images as images
from test_deploy import ROOT, green, steps, world

OLD_ONES = images.old_ones


@pytest.fixture(autouse=True)
def nothing_real(world, monkeypatch):
    monkeypatch.setattr(images, "old_ones", OLD_ONES)
    monkeypatch.setattr(images, "cluster_images", lambda: pytest.fail("a test reads the images of the cluster"))
    monkeypatch.setattr(deploy, "running", lambda: True)
    monkeypatch.setattr(ae, "run", lambda cmd, *a, **k: pytest.fail(f"a test runs {cmd[:5]}"))
    monkeypatch.setattr(ae, "registry", lambda path, *a: pytest.fail(f"a test calls the registry: {path}"))
    monkeypatch.setattr(ae, "kube", lambda *a, **k: pytest.fail(f"a test calls the cluster: {a[:3]}"))


def write(repo, path, *docs):
    for doc in docs:
        def change(tree, doc=doc):
            (tree / path).parent.mkdir(parents=True, exist_ok=True)
            (tree / path).write_text(yaml.safe_dump(doc))
        gitea.write("doc", change, repo)


def doc(tag, status="healthy", config="c1", migrate="m1", context="audit", service="audit"):
    return {"context": context, "commit": tag * 3, "configRevision": config, "status": status, "services": [{"name": service, "tag": tag, "migrateTag": migrate}]}


def releases(*docs, env="dev", name="audit"):
    write("gitops", f"envs/{env}/releases/{name}.yaml", *docs)


def built(*pairs, name="audit", migrate="m1"):
    write("builds", f"{name}.yaml", *({"context": name, "commit": f"{dev}{staging}", "services": [
        {"name": name, "images": {"dev": {"tag": dev, "migrateTag": migrate}, "staging": {"tag": staging, "migrateTag": migrate}}}]} for dev, staging in pairs))


def kept(repo="dev/agora-audit"):
    return sorted(tag for name, tag in images.kept() if name == repo and tag != "m1")


def test_the_running_image_and_one_older_one_stay(world):
    releases(*(doc(t) for t in ("a", "b", "c", "d")))
    built(("d", "sd"))
    assert kept() == ["c", "d"]


def test_a_release_with_other_settings_does_not_take_the_place_of_the_older_image(world):
    releases(doc("a"), doc("b"), doc("c"), doc("c", config="c2"))
    built(("c", "sc"))
    assert kept() == ["b", "c"]


def test_a_red_release_keeps_the_healthy_one_and_the_one_before_it(world):
    releases(doc("a"), doc("b"), doc("c"), doc("d", status="pending"))
    built(("d", "sd"))
    assert kept() == ["b", "c", "d"]


def test_after_a_rollback_both_versions_stay(world):
    releases(doc("a"), doc("b"), doc("c"), doc("b"))
    built(("c", "sc"))
    assert kept() == ["b", "c"]


def test_the_newest_build_waits_for_its_release(world):
    releases(doc("a"), doc("b"))
    built(("a", "sa"), ("b", "sb"), ("e", "se"))
    assert kept() == ["a", "b", "e"]


def test_a_release_of_dev_can_still_be_promoted(world):
    releases(doc("a"), doc("b"), doc("c"))
    built(("a", "sa"), ("b", "sb"), ("c", "sc"), ("e", "se"))
    releases(doc("s1"), doc("s2"), doc("s3"), env="staging")
    assert kept("staging/agora-audit") == ["s2", "s3", "sb", "sc", "se"]


def test_the_migration_image_of_a_context_stays(world):
    releases(doc("a", migrate="m0"), doc("b", migrate="m2"), doc("c", migrate="m3"))
    built(("c", "sc"))
    assert {t for r, t in images.kept() if r == "dev/agora-audit-migrations"} == {"m1", "m2", "m3"}


@pytest.fixture
def plane(world, monkeypatch):
    releases(*(doc(t) for t in ("a", "b", "c")))
    built(("c", "sc"))
    tags = {"dev/agora-audit": ["a", "b", "c", "z"], "agora-audit": ["old"], "gone/agora-audit": ["x"], "gitops-demo": ["1"], "dev/agora-audit-migrations": ["m0", "m1"]}
    log = {"registry": [], "cluster": [], "swept": 0}
    monkeypatch.setattr(images, "registry_tags", lambda: {(repo, tag) for repo, found in tags.items() for tag in found})
    monkeypatch.setattr(images, "used", lambda: {("dev/agora-audit", "z")})
    monkeypatch.setattr(images, "cluster_images", lambda: [
        {"id": "1", "repoTags": ["localhost:5001/dev/agora-audit:a"]},
        {"id": "2", "repoTags": ["localhost:5001/dev/agora-audit:a", "localhost:5001/dev/agora-audit:c"]},
        {"id": "3", "repoTags": ["localhost:5001/dev/agora-audit:z"]},
        {"id": "4", "repoTags": ["example.test/other/thing:1"]},
        {"id": "5", "repoTags": []},
        {"id": "6", "repoTags": ["localhost:5001/dev/agora-audit:notinregistry"]}])
    monkeypatch.setattr(images, "delete_tag", lambda repo, tag: log["registry"].append((repo, tag)))
    monkeypatch.setattr(images, "delete_from_cluster", lambda ids: log["cluster"].extend(ids))
    monkeypatch.setattr(images, "sweep", lambda: log.update(swept=log["swept"] + 1))
    return log


def test_only_old_images_of_this_repository_go(plane):
    images.clean()
    assert sorted(plane["registry"]) == [("dev/agora-audit", "a"), ("dev/agora-audit-migrations", "m0")]
    assert plane["cluster"] == ["1", "6"] and plane["swept"] == 1


def test_the_preview_deletes_nothing(plane, capsys):
    images.clean(preview=True)
    assert plane == {"registry": [], "cluster": [], "swept": 0}
    assert "dev/agora-audit:a" in capsys.readouterr().out


def test_nothing_is_deleted_while_the_ci_builds(plane, capsys):
    with ae.images_lock():
        images.clean()
    assert plane == {"registry": [], "cluster": [], "swept": 0} and "a build or a release runs" in capsys.readouterr().out


def test_without_releases_nothing_is_deleted(world, monkeypatch):
    monkeypatch.setattr(images, "used", lambda: set())
    monkeypatch.setattr(images, "registry_tags", lambda: {("dev/agora-audit", "a")})
    monkeypatch.setattr(images, "delete_tag", lambda *a: pytest.fail("deleted"))
    with pytest.raises(SystemExit, match="no release of a service"):
        images.clean()


def test_a_cluster_that_does_not_answer_deletes_nothing(monkeypatch):
    monkeypatch.setattr(ae, "kube", lambda *a, **k: type("R", (), {"returncode": 1, "stdout": "", "stderr": "refused"})())
    with pytest.raises(SystemExit, match="cluster does not answer"):
        images.used()


def test_the_images_of_the_cluster_are_read_from_its_objects(monkeypatch):
    spec = {"items": [{"spec": {"image": "localhost:5001/dev/agora-order:sha-1"}}, {"spec": {"image": "example.test/other/thing:1"}}]}
    monkeypatch.setattr(ae, "kube", lambda *a, **k: type("R", (), {"returncode": 0, "stdout": json.dumps(spec), "stderr": ""})())
    assert images.used() == {("dev/agora-order", "sha-1")}


def test_a_rollback_to_a_deleted_image_changes_nothing(world, steps, monkeypatch):
    releases(doc("a"), doc("b"))
    before = gitea.read(lambda tree: (tree / "envs/dev/releases/audit.yaml").read_text())
    monkeypatch.setattr(ae, "image_exists", lambda repo, tag: (repo, tag) != ("dev/agora-audit", "a"))
    with pytest.raises(SystemExit, match="dev/agora-audit:a is not in the registry"):
        deploy.rollback("dev", ["audit"], world)
    assert gitea.read(lambda tree: (tree / "envs/dev/releases/audit.yaml").read_text()) == before and steps["waited"] == 0


def test_every_automatic_release_ends_with_the_cleaning():
    steps_of = yaml.safe_load((ROOT / ".gitea/workflows/ci.yaml").read_text())["jobs"]["automatic"]["steps"]
    assert "old_images.py clean" in steps_of[-1]["run"] and "always()" in steps_of[-1]["if"] and "continue-on-error" not in steps_of[-1]


def test_a_migration_image_from_a_build_that_was_never_healthy_can_be_promoted(world):
    built(("b", "sb"), ("c", "sc"))
    built(("d", "sd"), migrate="m4")
    built(("e", "se"), migrate="m5")
    releases(doc("b"), doc("c"), doc("c", migrate="m4"))
    stay = images.kept()
    assert ("staging/agora-audit-migrations", "m4") in stay and ("staging/agora-audit", "sd") not in stay


def test_a_stopped_cluster_is_no_error(plane, monkeypatch, capsys):
    monkeypatch.setattr(deploy, "running", lambda: False)
    images.clean()
    assert plane == {"registry": [], "cluster": [], "swept": 0} and "does not run" in capsys.readouterr().out


def answer(body=b"{}", **headers):
    return type("A", (), {"read": lambda self: body, "headers": headers, "close": lambda self: None})()


def test_an_index_goes_with_its_parts(monkeypatch):
    calls = []

    def registry(path, method="GET"):
        calls.append((method, path))
        return answer(json.dumps({"manifests": [{"digest": "sha256:p"}]}).encode(), **{"Docker-Content-Digest": "sha256:i"})

    monkeypatch.setattr(ae, "registry", registry)
    images.delete_tag("dev/agora-audit", "a")
    assert [path for method, path in calls if method == "DELETE"] == ["dev/agora-audit/manifests/sha256:i", "dev/agora-audit/manifests/sha256:p"]


@pytest.mark.parametrize(("code", "raised"), [(404, False), (500, True)])
def test_the_registry_is_swept_after_a_failure_too(plane, monkeypatch, code, raised):
    def fail(repo, tag):
        raise urllib.error.HTTPError("", code, "", None, None)

    monkeypatch.setattr(images, "delete_tag", fail)
    if raised:
        with pytest.raises(urllib.error.HTTPError):
            images.clean()
    else:
        images.clean()
    assert plane["swept"] == 1


def test_a_release_whose_image_is_gone_is_refused(world, steps, monkeypatch):
    green(world, "audit")
    monkeypatch.setattr(ae, "image_exists", lambda repo, tag: False)
    with pytest.raises(SystemExit, match="is not in the registry"):
        deploy.deploy("dev", ["audit"], world)
    assert steps["waited"] == 0


def test_a_registry_that_does_not_answer_stops_no_rollback(world, monkeypatch, capsys):
    def down(repo, tag):
        raise urllib.error.URLError("refused")

    monkeypatch.setattr(ae, "image_exists", down)
    deploy.need_images("dev", {"audit": doc("a")})
    assert "the registry does not answer" in capsys.readouterr().out


def test_a_service_without_a_database_can_go_back(world, monkeypatch):
    there = {("dev/agora-shipping", "a"), ("dev/agora-shipping", "b")}
    monkeypatch.setattr(ae, "image_exists", lambda repo, tag: (repo, tag) in there)
    deploy.need_images("dev", {"shipping": doc("a", migrate="b", context="shipping", service="shipping")})
    with pytest.raises(SystemExit, match="dev/agora-shipping-migrations:z is not in the registry"):
        deploy.need_images("dev", {"shipping": doc("a", migrate="z", context="shipping", service="shipping")})
