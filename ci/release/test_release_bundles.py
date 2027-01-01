# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Check the filenames, contents and reproducibility of distribution archives."""

import hashlib
import tarfile
import tempfile
import unittest
from pathlib import Path

from bundle import PLATFORMS, PROGRAMS, pack, verify


class ReleaseBundlesTest(unittest.TestCase):
    def test_archive_members_and_checksums(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            license_file = root / "LICENSE"
            license_file.write_bytes(b"License\n")
            for name in PROGRAMS:
                (root / name).mkdir()
                for platform in PLATFORMS:
                    suffix = ".exe" if platform.startswith("windows_") else ""
                    (root / name / f"{name}-{platform}{suffix}").write_bytes(
                        f"{name} {platform}\n".encode()
                    )

            first, second = root / "first", root / "second"
            pack(root, license_file, first, PLATFORMS)
            pack(root, license_file, second, tuple(reversed(PLATFORMS)))
            verify(root, license_file, first, PLATFORMS)
            checksums = []
            for platform in sorted(PLATFORMS):
                with self.subTest(platform=platform):
                    filename = f"awerk-{platform}.tar.gz"
                    output = (first / filename).read_bytes()
                    self.assertEqual(output, (second / filename).read_bytes())
                    checksums.append(f"{hashlib.sha256(output).hexdigest()}  {filename}")
                    suffix = ".exe" if platform.startswith("windows_") else ""
                    expected = {"LICENSE": (b"License\n", 0o644)}
                    expected.update(
                        {
                            name + suffix: (f"{name} {platform}\n".encode(), 0o755)
                            for name in PROGRAMS
                        }
                    )
                    with tarfile.open(first / filename, "r:gz") as archive:
                        self.assertEqual(archive.getnames(), sorted(expected))
                        for member in archive.getmembers():
                            content, mode = expected[member.name]
                            self.assertTrue(member.isfile())
                            self.assertEqual(member.mode, mode)
                            self.assertEqual(member.mtime, 0)
                            self.assertEqual(archive.extractfile(member).read(), content)
            self.assertEqual(
                (first / "SHA256SUMS").read_text(encoding="ascii").splitlines(),
                checksums,
            )

    def test_rejects_incomplete_or_changed_linux_bundle(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            license_file = root / "LICENSE"
            license_file.write_bytes(b"License\n")
            platform = "linux_amd64"
            for name in PROGRAMS:
                (root / name).mkdir()
                (root / name / f"{name}-{platform}").write_bytes(name.encode())

            destination = root / "release"
            pack(root, license_file, destination, (platform,))
            license_file.write_bytes(b"Changed\n")
            with self.assertRaisesRegex(ValueError, "content mismatch for LICENSE"):
                verify(root, license_file, destination, (platform,))

            license_file.write_bytes(b"License\n")
            (root / "awerkup" / f"awerkup-{platform}").write_bytes(b"")
            pack(root, license_file, destination, (platform,))
            with self.assertRaisesRegex(ValueError, "invalid archive member awerkup"):
                verify(root, license_file, destination, (platform,))

            target = destination / f"awerk-{platform}.tar.gz"
            with tarfile.open(target, "w:gz") as archive:
                archive.add(license_file, arcname="LICENSE")
            with self.assertRaisesRegex(ValueError, "unexpected archive members"):
                verify(root, license_file, destination, (platform,))
