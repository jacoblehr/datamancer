"""Exercise the bundle check on synthetic plists and Mach-O images without macOS."""

from pathlib import Path
import plistlib
import struct
import subprocess
import sys
import tempfile
import unittest


CHECKER = Path(__file__).with_name("check_macos_bundle.py")


def thin(major, minor=0, *, legacy=False, cpu=0x0100000C, platform=1):
    version = (major << 16) | (minor << 8)
    # The SDK version is deliberately newer than the minimum; it is not a deployment target.
    if legacy:
        command = struct.pack("<IIII", 0x24, 16, version, 26 << 16)
    else:
        command = struct.pack("<IIIIII", 0x32, 24, platform, version, 26 << 16, 0)
    return struct.pack("<8I", 0xFEEDFACF, cpu, 0, 2, 1, len(command), 0, 0) + command


def universal(*slices):
    offset = 4096
    table = struct.pack(">II", 0xCAFEBABE, len(slices))
    for cpu, data in slices:
        table += struct.pack(">IIIII", cpu, 0, offset, len(data), 12)
        offset += 4096
    return table.ljust(4096, b"\0") + b"".join(data.ljust(4096, b"\0") for _, data in slices)


class BundleMinimumTest(unittest.TestCase):
    def setUp(self):
        directory = self.enterContext(tempfile.TemporaryDirectory())
        self.app = Path(directory) / "Datamancer Fixture.app"
        self.write("Contents/MacOS/Datamancer", thin(15))
        self.write("Contents/Resources/readme.txt", b"This is not an executable.")
        self.write_plist("15.0")

    def write(self, relative_path, data):
        path = self.app / relative_path
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)

    def write_plist(self, minimum):
        metadata = {"LSMinimumSystemVersion": minimum} if minimum is not None else {}
        self.write("Contents/Info.plist", plistlib.dumps(metadata, fmt=plistlib.FMT_BINARY))

    def run_check(self):
        return subprocess.run(
            [sys.executable, str(CHECKER), str(self.app)], capture_output=True, text=True, timeout=5, check=False
        )

    def test_accepts_equal_or_older_targets(self):
        self.write_plist("15")
        self.write("Contents/MacOS/datamancer-backend", thin(10, 15, legacy=True))
        result = self.run_check()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Checked 2 bundled Mach-O binaries", result.stdout)

    def test_rejects_published_bundle_mismatch(self):
        self.write_plist("10.13")
        self.write("Contents/MacOS/Datamancer", thin(10, 13, legacy=True))
        self.write("Contents/MacOS/datamancer-backend", thin(15))
        result = self.run_check()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("Contents/MacOS/datamancer-backend requires macOS 15.0.0", result.stderr)
        self.assertIn("LSMinimumSystemVersion is 10.13.0", result.stderr)

    def test_checks_every_slice_and_nested_bundle_path(self):
        self.write_plist("15.9")
        self.write(
            "Contents/Frameworks/Helper.framework/Versions/A/Helper",
            universal((0x01000007, thin(15, 9, cpu=0x01000007)), (0x0100000C, thin(15, 10))),
        )
        result = self.run_check()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("Versions/A/Helper requires macOS 15.10.0", result.stderr)

    def test_rejects_missing_or_invalid_plist_minimum(self):
        for version in (None, "15 beta", 15):
            with self.subTest(version=version):
                self.write_plist(version)
                result = self.run_check()
                self.assertEqual(result.returncode, 1, result.stderr)
                self.assertIn("missing or invalid LSMinimumSystemVersion", result.stderr)

    def test_rejects_malformed_plist(self):
        self.write("Contents/Info.plist", b"<?xml version='1.0'?><plist><dict>")
        result = self.run_check()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("invalid Info.plist", result.stderr)

    def test_rejects_truncated_macho(self):
        self.write("Contents/MacOS/datamancer-backend", thin(15)[:-1])
        result = self.run_check()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("datamancer-backend: invalid Mach-O load command table", result.stderr)

    def test_rejects_slice_without_macos_target(self):
        self.write("Contents/MacOS/datamancer-backend", thin(15, platform=2))
        result = self.run_check()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("datamancer-backend: Mach-O slice has no macOS deployment target", result.stderr)

    def test_rejects_bundle_without_macho(self):
        (self.app / "Contents/MacOS/Datamancer").unlink()
        result = self.run_check()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("found no bundled Mach-O binaries", result.stderr)


if __name__ == "__main__":
    unittest.main()
