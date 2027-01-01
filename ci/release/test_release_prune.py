# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Verify awerk bundle retention against a mocked GitHub inventory."""

import contextlib
import io
import json
import subprocess
import unittest
from datetime import UTC, datetime, timedelta
from unittest.mock import patch

import prune

NOW = datetime(2027, 1, 1, tzinfo=UTC)
OPTED_IN = {
    "GITHUB_REPOSITORY": prune.REPO,
    "GITHUB_REF": "refs/heads/main",
    "GITHUB_EVENT_NAME": "workflow_dispatch",
    "AWERK_RELEASE_PRUNING_ENABLED": "true",
}


def tag(count: int) -> str:
    return f"v0.1.0-dev.{count}_abcdef0"


def dated_version(identifier: int, days: int, *tags: str, recent: int | None = None) -> dict:
    return {
        "id": identifier,
        "created_at": (NOW - timedelta(days=days)).isoformat(),
        "updated_at": (NOW - timedelta(days=days if recent is None else recent)).isoformat(),
        "metadata": {"container": {"tags": list(tags)}},
    }


class GitHub:
    def __init__(self, listed: list[dict], release_counts=range(1, 13)):
        self.listed = listed[:]
        self.tagged = [tag(count).replace("_", "+") for count in release_counts]
        self.unlisted = 0
        self.deleted = []
        self.refused = set()
        self.reads = 0

    def __call__(self, *args: str) -> str:
        path = args[-1]
        if args[:2] == ("-X", "DELETE"):
            if path in self.refused:
                raise subprocess.CalledProcessError(1, ("gh", *args))
            self.deleted.append(path)
            if "/versions/" in path:
                identifier = int(path.rpartition("/")[2])
                self.listed = [item for item in self.listed if item["id"] != identifier]
            return ""
        if path == prune.PACKAGE:
            return json.dumps({"version_count": len(self.listed) + self.unlisted})
        if path == f"{prune.PACKAGE}/versions?per_page=100":
            self.reads += 1
            return json.dumps([self.listed])
        if path == f"{prune.REFS}/matching-refs/tags/v":
            return json.dumps([[{"ref": f"refs/tags/{name}"} for name in self.tagged]])
        raise AssertionError(args)


class PruneTest(unittest.TestCase):
    def test_age_and_newest_release_protections(self):
        api = GitHub([
            dated_version(1, 15, tag(1)),
            dated_version(2, 15, tag(2), recent=2),
            dated_version(3, 60, tag(3)),
            dated_version(10, 60, tag(1), "stable"),
            dated_version(20, 2, tag(20)),
            dated_version(21, 0, tag(21)),
            dated_version(22, 20),
        ])
        with patch.object(prune, "gh", api), contextlib.redirect_stdout(io.StringIO()) as log:
            prune.run(apply=False, now=NOW)
        self.assertEqual(api.deleted, [])
        self.assertEqual(log.getvalue().splitlines(), [
            f"would delete {prune.PACKAGE}/versions/1",
            f"would delete {prune.PACKAGE}/versions/20",
        ])

    def test_apply_stops_on_incomplete_inventory(self):
        api = GitHub([dated_version(1, 30, tag(1))])
        api.unlisted = 1
        with patch.object(prune, "gh", api), patch.dict(prune.os.environ, OPTED_IN, clear=True):
            with self.assertRaisesRegex(ValueError, "inventory is incomplete"):
                prune.run(apply=True, now=NOW)
        self.assertEqual(api.deleted, [])

    def test_apply_requires_the_opted_in_workflow(self):
        with patch.object(prune, "gh") as invoke, patch.dict(prune.os.environ, {}, clear=True):
            with self.assertRaisesRegex(ValueError, "main-branch workflow dispatch"):
                prune.run(apply=True, now=NOW)
            invoke.assert_not_called()

    def test_apply_only_deletes_tags_for_retired_bundles(self):
        api = GitHub([dated_version(1, 30, tag(1)), dated_version(3, 40, tag(3))])
        with (
            patch.object(prune, "gh", api),
            patch.dict(prune.os.environ, OPTED_IN, clear=True),
            contextlib.redirect_stdout(io.StringIO()),
        ):
            prune.run(apply=True, now=NOW)
        self.assertEqual(api.deleted, [
            f"{prune.PACKAGE}/versions/1",
            f"{prune.REFS}/refs/tags/v0.1.0-dev.1%2Babcdef0",
        ])
        self.assertEqual(api.reads, 3)

    def test_failed_delete_preserves_git_tags(self):
        api = GitHub([dated_version(1, 30, tag(1)), dated_version(2, 20, tag(2))])
        api.refused.add(f"{prune.PACKAGE}/versions/2")
        with (
            patch.object(prune, "gh", api),
            patch.dict(prune.os.environ, OPTED_IN, clear=True),
            contextlib.redirect_stdout(io.StringIO()),
        ):
            with self.assertRaises(subprocess.CalledProcessError):
                prune.run(apply=True, now=NOW)
        self.assertEqual(api.deleted, [f"{prune.PACKAGE}/versions/1"])

    def test_missing_release_tags_protect_all_versions(self):
        api = GitHub([dated_version(1, 30, tag(1))], release_counts=[])
        with patch.object(prune, "gh", api), patch.dict(prune.os.environ, OPTED_IN, clear=True):
            with self.assertRaisesRegex(ValueError, "no awerk development tags"):
                prune.run(apply=True, now=NOW)
        self.assertEqual(api.deleted, [])
