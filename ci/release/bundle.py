#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Pack reproducible archives compatible with awerkup."""

import argparse
import gzip
import hashlib
import tarfile
from pathlib import Path

PLATFORMS = ("linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64", "windows_arm64")
PROGRAMS = ("awerk", "awerk-server", "awerk-worker", "awerkup")


def bundle_members(
    binaries: Path, license_file: Path, platform: str
) -> dict[str, tuple[Path, int]]:
    suffix = ".exe" if platform.startswith("windows_") else ""
    members = {"LICENSE": (license_file, 0o644)}
    for name in PROGRAMS:
        source = binaries / name / f"{name}-{platform}{suffix}"
        members[name + suffix] = (source, 0o755)
    return members


def pack(
    binaries: Path,
    license_file: Path,
    destination: Path,
    platforms: tuple[str, ...],
) -> None:
    destination.mkdir(parents=True, exist_ok=True)
    checksums = []
    for platform in sorted(platforms):
        members = bundle_members(binaries, license_file, platform)
        target = destination / f"awerk-{platform}.tar.gz"
        # Leave file names, timestamps and owners out of the archive headers.
        with (
            target.open("wb") as raw,
            gzip.GzipFile(
                filename="", mode="wb", fileobj=raw, mtime=0, compresslevel=6
            ) as zipped,
            tarfile.open(
                fileobj=zipped, mode="w", format=tarfile.USTAR_FORMAT
            ) as archive,
        ):
            for name, (source, mode) in sorted(members.items()):
                info = tarfile.TarInfo(name)
                info.size, info.mode = source.stat().st_size, mode
                with source.open("rb") as content:
                    archive.addfile(info, content)
        with target.open("rb") as content:
            digest = hashlib.file_digest(content, "sha256").hexdigest()
        checksums.append(f"{digest}  {target.name}\n")
    (destination / "SHA256SUMS").write_text(
        "".join(checksums), encoding="ascii", newline="\n"
    )


def verify(
    binaries: Path,
    license_file: Path,
    destination: Path,
    platforms: tuple[str, ...],
) -> None:
    for platform in platforms:
        target = destination / f"awerk-{platform}.tar.gz"
        expected = bundle_members(binaries, license_file, platform)
        with tarfile.open(target, "r:gz") as archive:
            if sorted(archive.getnames()) != sorted(expected):
                raise ValueError(f"{target}: unexpected archive members")
            for member in archive.getmembers():
                source, mode = expected[member.name]
                if not member.isfile() or member.mode != mode or member.size == 0:
                    raise ValueError(f"{target}: invalid archive member {member.name}")
                with (
                    archive.extractfile(member) as archived,
                    source.open("rb") as original,
                ):
                    archived_digest = hashlib.file_digest(archived, "sha256").digest()
                    original_digest = hashlib.file_digest(original, "sha256").digest()
                    if archived_digest != original_digest:
                        raise ValueError(
                            f"{target}: content mismatch for {member.name}"
                        )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verify", action="store_true")
    parser.add_argument("binaries", type=Path)
    parser.add_argument("license", type=Path)
    parser.add_argument("destination", type=Path)
    parser.add_argument("platforms", choices=PLATFORMS, nargs="+")
    args = parser.parse_args()
    operation = verify if args.verify else pack
    operation(
        args.binaries,
        args.license,
        args.destination,
        tuple(dict.fromkeys(args.platforms)),
    )
