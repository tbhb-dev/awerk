#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -eu

cd "$(dirname "$0")/.."
bazel build //design/afakt/tokens:pkg //design/afakt/ui:pkg //design/afakt/fixtures:pkg
output=$(bazel info bazel-bin)

# Keep the checked-in workspace manifests in place. The digest ledger tracks
# which staged files a later bootstrap can safely replace or remove.
python3 - "$output" <<'PY'
import hashlib
import json
import shutil
import sys
from pathlib import Path

packages = Path("design/afakt")
output = Path(sys.argv[1]) / packages
reserved = {"BUILD", "BUILD.bazel", ".bootstrap-files.json", "node_modules"}


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def inputs(source):
    if not (source / "package.json").is_file():
        raise SystemExit(f"Missing Bazel package output at {source}")
    return {
        path.relative_to(source).as_posix(): path
        for path in source.rglob("*")
        if path.is_file()
        and path != source / "package.json"
        and not reserved.intersection(path.relative_to(source).parts)
    }


def destination(root, name):
    relative = Path(name)
    if relative.is_absolute() or not relative.parts or ".." in relative.parts:
        raise SystemExit(f"Invalid staged file path: {name}")
    path = root / relative
    if path.is_symlink() or any(
        parent.is_symlink() or (parent.exists() and not parent.is_dir())
        for parent in path.parents
        if parent.is_relative_to(root)
    ):
        raise SystemExit(f"Refusing to follow or overwrite a local path: {path}")
    return path


plans = []
for name in ("tokens", "ui", "fixtures"):
    root = packages / name
    ledger = destination(root, ".bootstrap-files.json")
    previous = json.loads(ledger.read_text()) if ledger.exists() else {}
    sources = inputs(output / name / "pkg")
    staged = {}
    copies = []
    removals = []

    for path in sorted(previous.keys() | sources.keys()):
        target = destination(root, path)
        expected = digest(sources[path]) if path in sources else None
        found = digest(target) if target.is_file() else None
        if target.exists() and (
            found is None or found not in (previous.get(path), expected)
        ):
            raise SystemExit(f"Refusing to overwrite or remove a local file: {target}")

        if expected is None:
            if target.exists():
                removals.append(target)
        elif path in previous or not target.exists():
            staged[path] = expected
            if found != expected:
                copies.append((sources[path], target))

    plans.append((ledger, staged, copies, removals))

for ledger, staged, copies, removals in plans:
    for source, target in copies:
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
    for target in removals:
        target.unlink()
    ledger.write_text(json.dumps(staged, indent=2) + "\n")
PY
