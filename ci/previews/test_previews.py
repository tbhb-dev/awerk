# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Exercise docs preview resolution and comment links without contacting GitHub."""

import datetime as dt
import importlib.util
import pathlib
import re
import tempfile
import types
import urllib.parse

ROOT = pathlib.Path(__file__).resolve().parents[2]
PREVIEWS = ROOT / "ci" / "previews"


def workflow(name: str) -> str:
    return (ROOT / ".github" / "workflows" / f"previews-{name}.yml").read_text()


def load_script(name: str = "resolve") -> types.ModuleType:
    spec = importlib.util.spec_from_file_location(name, PREVIEWS / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


REPO = "tbhb-dev/awerk"
NOW = dt.datetime.now(dt.UTC)


class GitHub:
    """The API answers that resolve.py reads."""

    def __init__(self) -> None:
        self.pulls: list[dict] = []
        self.deployments: list[dict] = []  # Newest first, as GitHub lists them.
        self.artifacts = [{"name": "preview-docs", "expired": False}]

    def open(
        self, number: int, sha: str, repo: str = REPO, state: str = "open"
    ) -> None:
        head = {"sha": sha, "ref": "work", "repo": {"full_name": repo}}
        pull = {"number": number, "state": state, "base": {"ref": "main"}}
        self.pulls.append(pull | {"head": head})

    def record(
        self, pr: int, sha: str, state: str = "success", suffix: str = ""
    ) -> None:
        record = {"id": len(self.deployments), "sha": sha, "state": state}
        record["description"] = f"pr-{pr} preview of docs{suffix}"
        self.deployments.insert(0, record)

    def __call__(self, path: str) -> object:
        url = urllib.parse.urlsplit(path)
        query = dict(urllib.parse.parse_qsl(url.query))
        parts = url.path.removeprefix(f"repos/{REPO}/").split("/")
        if parts == ["pulls"]:
            found = [p for p in self.pulls if p["state"] == "open"]
            if "head" in query:
                head = query["head"]
                found = [p for p in found if f"tbhb-dev:{p['head']['ref']}" == head]
            return found
        if parts[0] == "pulls":
            return next(p for p in self.pulls if p["number"] == int(parts[1]))
        if parts == ["deployments"]:
            docs = query["environment"] == "preview-docs"
            found = self.deployments if docs else []
            return [d for d in found if query.get("sha", d["sha"]) == d["sha"]]
        if parts[0] == "deployments":
            number = int(parts[1])
            state = next(d["state"] for d in self.deployments if d["id"] == number)
            return [{"state": state}]
        if parts[-1] == "artifacts":
            return {"artifacts": self.artifacts}
        if parts[-1] == "runs":
            run = {"id": 7, "head_branch": "work", "created_at": NOW.isoformat()}
            return {"workflow_runs": [run | {"head_repository": {"full_name": REPO}}]}
        raise AssertionError(path)


def test_a_push_before_its_pull_request_deploys_once() -> None:
    resolve, api = load_script(), GitHub()
    previews = resolve.Previews(api, REPO)
    want = [{"pr": 5, "site": "docs", "sha": "a", "run": 7}]
    assert previews.after_build(7, "work", "a") == []
    assert previews.sweep(NOW) == []
    # The pull request opens. It may conflict with main: nothing here asks.
    api.open(5, "a")
    assert previews.sweep(NOW) == want
    assert previews.sweep(NOW + resolve.RETENTION) == []
    api.record(5, "a")
    assert previews.sweep(NOW) == []
    assert previews.after_build(7, "work", "a") == []
    # Cleanup marks it inactive on close; a reopened pull request deploys again.
    api.deployments[0]["state"] = "inactive"
    assert previews.sweep(NOW) == want
    # A force push back to an earlier commit deploys it again.
    api.deployments[0]["state"] = "success"
    api.record(5, "b")
    assert previews.sweep(NOW) == want


def test_the_schedule_does_not_retry_a_failed_deploy() -> None:
    api = GitHub()
    previews = load_script().Previews(api, REPO)
    api.open(5, "a")
    api.record(5, "a", "failure", " failed")
    assert previews.sweep(NOW) == []
    assert previews.after_build(7, "work", "a")


def test_only_an_open_pull_request_of_this_repository_deploys() -> None:
    api = GitHub()
    previews = load_script().Previews(api, REPO)
    api.open(1, "a", repo="someone/awerk")
    api.open(2, "old")
    api.open(3, "a", state="closed")
    assert previews.after_build(7, "work", "a") == []
    # The schedule takes the fork's pull request out too.
    assert [t["pr"] for t in previews.sweep(NOW)] == [2]


def test_an_artifact_cannot_name_another_pull_request() -> None:
    resolve, api = load_script(), GitHub()
    api.open(5, "a")
    api.open(6, "b")
    api.artifacts = [
        {"name": "preview-docs", "expired": False, "pr": 6},
        {"name": "preview-6", "expired": False},
    ]
    targets = resolve.Previews(api, REPO).after_build(7, "work", "a")
    assert [(t["pr"], t["sha"]) for t in targets] == [(5, "a")]
    text = workflow("deploy")
    assert "pull_requests[" not in text
    assert re.findall(r"^ +PR: (.*)$", text, re.MULTILINE) == ["${{ matrix.pr }}"]
    with tempfile.NamedTemporaryFile("r") as out:
        env = {"GITHUB_REPOSITORY": REPO, "GITHUB_OUTPUT": out.name}
        env |= {"EVENT": "workflow_run", "GITHUB_RUN_ATTEMPT": "1"}
        for pr in ("5", "6"):
            resolve.main(
                "check", env | {"PR": pr, "SITE": "docs", "HEAD_SHA": "a"}, api
            )
        assert out.read().split() == ["deploy=true", "deploy=false"]


def test_changed_pages_are_safe_and_limited() -> None:
    comment = load_script("comment")
    names = [
        "../index.md",
        "x/../page.md",
        "[bad](https://bad).md",
        "x.md\n",
        "image.png",
    ]
    files = [
        {"filename": f"docs/src/content/docs/{name}", "status": "added"}
        for name in names
    ]
    files += [{"filename": "docs/src/content/docs/gone.md", "status": "removed"}]
    files += [
        {"filename": f"docs/src/content/docs/page_{i}.mdx", "status": "added"}
        for i in range(12)
    ]
    links = comment.pages(files, "https://preview.example.com")
    assert len(links) == 10
    assert links[0] == r"- [page\_0](https://preview.example.com/page_0/)"


def test_only_comment_jobs_write_pull_requests() -> None:
    for name, dependency in (("deploy", "deploy"), ("cleanup", "cleanup")):
        other, comment = workflow(name).split("\n  comment:\n")
        assert "pull-requests: write" not in other
        assert "pull-requests: write" in comment
        assert "secrets." not in comment
        assert "environment:" not in comment
        assert "ref: main" in comment
        assert f"needs: [resolve, {dependency}]" in comment
        assert "group: previews-comment-${{ matrix.number }}" in comment
        assert "cancel-in-progress: false" in comment
