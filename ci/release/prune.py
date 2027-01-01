#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Plan the expiry of awerk development bundles and their matching Git tags."""

import argparse
import json
import os
import re
import subprocess
import sys
import urllib.parse
from collections.abc import Mapping
from datetime import UTC, datetime, timedelta
from typing import NamedTuple

REPO = "tbhb-dev/awerk"
PACKAGE = "/orgs/tbhb-dev/packages/container/awerk-bundle"
REFS = f"repos/{REPO}/git"
BUNDLE_AGE = timedelta(days=14)
UNTAGGED_AGE = timedelta(days=1)
KEEP = 10
VERSION = r"v\d+\.\d+\.0-dev\.(\d+)"
GIT_TAG = re.compile(VERSION + r"\+[0-9a-f]{7,40}")
OCI_TAG = re.compile(VERSION + r"_[0-9a-f]{7,40}")


class Plan(NamedTuple):
    versions: list[int]
    tags: list[str]


def gh(*args: str) -> str:
    return subprocess.check_output(("gh", "api", *args), text=True)


def pages(path: str) -> list[dict]:
    return [
        entry
        for page in json.loads(gh("--paginate", "--slurp", path))
        for entry in page
    ]


def inventory() -> tuple[dict[str, str], list[dict]]:
    refs = pages(f"{REFS}/matching-refs/tags/v")
    tags = (entry["ref"].removeprefix("refs/tags/") for entry in refs)
    tagged = {tag.replace("+", "_"): tag for tag in tags if GIT_TAG.fullmatch(tag)}
    if not tagged:
        raise ValueError("GitHub lists no awerk development tags")

    summary = json.loads(gh(PACKAGE))
    count = summary["version_count"]
    listed = pages(f"{PACKAGE}/versions?per_page=100")
    ids = {entry["id"] for entry in listed}
    if type(count) is not int or count != len(ids) or len(ids) != len(listed):
        raise ValueError("the awerk-bundle version inventory is incomplete")
    if any(type(identifier) is not int or identifier < 1 for identifier in ids):
        raise ValueError("the awerk-bundle inventory has an invalid version ID")
    return (tagged, sorted(listed, key=lambda entry: entry["id"]))


def tags_of(version: dict) -> set[str]:
    return set(version["metadata"]["container"]["tags"])


def plan(tagged: dict[str, str], listed: list[dict], now: datetime) -> Plan:
    numbered = {
        name: int(match[1])
        for name, tag in tagged.items()
        if (match := GIT_TAG.fullmatch(tag))
    }
    counts = sorted(set(numbered.values()))
    cutoff = counts[max(0, len(counts) - KEEP)]
    staying: set[str] = set()
    dropping: set[str] = set()
    versions = []

    for entry in listed:
        names = tags_of(entry)
        created = datetime.fromisoformat(entry["created_at"])
        updated = datetime.fromisoformat(entry["updated_at"])
        published = names & numbered.keys()
        age = BUNDLE_AGE if published else UNTAGGED_AGE
        if (
            not names
            or any(not OCI_TAG.fullmatch(name) for name in names)
            or any(numbered[name] >= cutoff for name in published)
            or max(created, updated) >= now - age
        ):
            staying.update(names)
            continue
        versions.append((created, entry["id"]))
        dropping.update(names & tagged.keys())

    return Plan(
        [identifier for _, identifier in sorted(versions)],
        sorted(tagged[name] for name in dropping - staying),
    )


def may_apply(env: Mapping[str, str]) -> bool:
    return (
        env.get("GITHUB_REPOSITORY") == REPO
        and env.get("GITHUB_REF") == "refs/heads/main"
        and env.get("GITHUB_EVENT_NAME") == "workflow_dispatch"
        and env.get("AWERK_RELEASE_PRUNING_ENABLED") == "true"
    )


def run(*, apply: bool, now: datetime) -> None:
    if apply and not may_apply(os.environ):
        raise ValueError("apply requires an enabled main-branch workflow dispatch")

    found = inventory()
    expired = plan(*found, now)
    for identifier in expired.versions:
        print(f"would delete {PACKAGE}/versions/{identifier}")
    for tag in expired.tags:
        print(f"would delete Git tag {tag}")
    if not apply or not expired.versions:
        return

    if inventory() != found:
        raise ValueError("release inventory changed after planning")

    for identifier in expired.versions:
        gh("-X", "DELETE", f"{PACKAGE}/versions/{identifier}")

    # Keep tags if a new version started using them while the old ones were deleted.
    tagged, remaining = inventory()
    in_use = set().union(*(tags_of(version) for version in remaining))
    for tag in expired.tags:
        oci_tag = tag.replace("+", "_")
        if tagged.get(oci_tag) == tag and oci_tag not in in_use:
            escaped = urllib.parse.quote(tag, safe="")
            gh("-X", "DELETE", f"{REFS}/refs/tags/{escaped}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true", help="apply the plan instead of printing it only")
    args = parser.parse_args()
    try:
        run(apply=args.apply, now=datetime.now(UTC))
    except (KeyError, TypeError, ValueError, subprocess.CalledProcessError) as exc:
        sys.exit(f"release pruning stopped: {exc}")


if __name__ == "__main__":
    main()
