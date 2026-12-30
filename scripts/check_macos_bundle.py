#!/usr/bin/env python3
"""Check that a Datamancer .app advertises at least the minimum of every Mach-O slice."""

import argparse
import os
from pathlib import Path
import plistlib
import re
import stat
import struct
import sys
from xml.parsers.expat import ExpatError


# Mach-O magic, byte order, and whether the header or slice table is 64-bit.
THIN_HEADERS = {
    b"\xfe\xed\xfa\xce": (">", False),
    b"\xce\xfa\xed\xfe": ("<", False),
    b"\xfe\xed\xfa\xcf": (">", True),
    b"\xcf\xfa\xed\xfe": ("<", True),
}
FAT_HEADERS = {
    b"\xca\xfe\xba\xbe": (">", False),
    b"\xbe\xba\xfe\xca": ("<", False),
    b"\xca\xfe\xba\xbf": (">", True),
    b"\xbf\xba\xfe\xca": ("<", True),
}
LC_VERSION_MIN_MACOSX = 0x24
LC_BUILD_VERSION = 0x32
PLATFORM_MACOS = 1
MAX_SLICES = 32
MAX_LOAD_COMMANDS = 4096
MAX_BUNDLE_ENTRIES = 16384
MAX_PLIST_BYTES = 1024 * 1024


def read_fields(binary, layout, offset, end):
    fields = struct.Struct(layout)
    if offset + fields.size > end:
        raise ValueError("truncated Mach-O metadata")
    binary.seek(offset)
    data = binary.read(fields.size)
    if len(data) != fields.size:
        raise ValueError("truncated Mach-O metadata")
    return fields.unpack(data)


def slice_minimum(binary, start, end):
    magic, = read_fields(binary, "4s", start, end)
    if magic not in THIN_HEADERS:
        raise ValueError("slice is not a Mach-O image")
    order, wide = THIN_HEADERS[magic]
    command_count, commands_size = read_fields(binary, order + "II", start + 16, end)
    offset = start + (32 if wide else 28)
    commands_end = offset + commands_size
    if commands_end > end or not 1 <= command_count <= MAX_LOAD_COMMANDS:
        raise ValueError(f"invalid Mach-O load command table ({command_count} commands)")

    minimum = 0
    for _ in range(command_count):
        command, size = read_fields(binary, order + "II", offset, commands_end)
        command_end = offset + size
        if size < 8 or command_end > commands_end:
            raise ValueError("invalid Mach-O load command size")
        if command == LC_BUILD_VERSION:
            platform, version, _, tool_count = read_fields(binary, order + "IIII", offset + 8, command_end)
            if size != 24 + 8 * tool_count:
                raise ValueError("invalid LC_BUILD_VERSION tool table")
            if platform == PLATFORM_MACOS:
                minimum = max(minimum, version)
        elif command == LC_VERSION_MIN_MACOSX:
            version, _ = read_fields(binary, order + "II", offset + 8, command_end)
            minimum = max(minimum, version)
        offset = command_end

    if offset != commands_end:
        raise ValueError("Mach-O load commands do not fill the command table")
    if minimum == 0:
        raise ValueError("Mach-O slice has no macOS deployment target")
    return minimum >> 16, (minimum >> 8) & 255, minimum & 255


def binary_minimum(path):
    with path.open("rb") as binary:
        end = os.fstat(binary.fileno()).st_size
        magic = binary.read(4)
        if magic in THIN_HEADERS:
            return slice_minimum(binary, 0, end)
        if magic not in FAT_HEADERS:
            return None

        order, wide = FAT_HEADERS[magic]
        slice_count, = read_fields(binary, order + "I", 4, end)
        if not 1 <= slice_count <= MAX_SLICES:
            raise ValueError(f"invalid Mach-O slice count: {slice_count}")
        layout = order + ("IIQQII" if wide else "IIIII")
        entry_size = struct.calcsize(layout)
        table_end = 8 + entry_size * slice_count
        minimum = (0, 0, 0)
        for index in range(slice_count):
            _, _, start, size, *_ = read_fields(binary, layout, 8 + entry_size * index, end)
            if start < table_end or start + size > end:
                raise ValueError(f"invalid Mach-O bounds for slice {index + 1}")
            minimum = max(minimum, slice_minimum(binary, start, start + size))
        return minimum


def plist_minimum(plist_path):
    with plist_path.open("rb") as plist:
        data = plist.read(MAX_PLIST_BYTES + 1)
    if len(data) > MAX_PLIST_BYTES:
        raise ValueError(f"{plist_path}: Info.plist exceeds {MAX_PLIST_BYTES} bytes")
    try:
        metadata = plistlib.loads(data)
    except (ValueError, plistlib.InvalidFileException, ExpatError) as error:
        raise ValueError(f"{plist_path}: invalid Info.plist: {error}") from error
    version = metadata.get("LSMinimumSystemVersion") if isinstance(metadata, dict) else None
    if not isinstance(version, str) or not re.fullmatch(r"[0-9]{1,5}(\.[0-9]{1,5}){0,2}", version):
        raise ValueError(f"{plist_path}: missing or invalid LSMinimumSystemVersion")
    return tuple(map(int, (version + ".0.0").split(".")[:3]))


def raise_walk_error(error):
    raise error


def check_bundle(app):
    declared = plist_minimum(app / "Contents/Info.plist")
    declared_text = ".".join(map(str, declared))
    entry_count = binary_count = 0
    # The real files in versioned frameworks are scanned in place; don't follow their aliases.
    for directory, subdirectories, filenames in os.walk(app, onerror=raise_walk_error, followlinks=False):
        entry_count += len(subdirectories) + len(filenames)
        if entry_count > MAX_BUNDLE_ENTRIES:
            raise ValueError(f"{app}: bundle exceeds {MAX_BUNDLE_ENTRIES} entries")
        for filename in filenames:
            path = Path(directory) / filename
            if not stat.S_ISREG(path.lstat().st_mode):
                continue
            try:
                minimum = binary_minimum(path)
            except ValueError as error:
                raise ValueError(f"{path.relative_to(app)}: {error}") from error
            if minimum is None:
                continue
            binary_count += 1
            if minimum > declared:
                required_text = ".".join(map(str, minimum))
                raise ValueError(
                    f"{path.relative_to(app)} requires macOS {required_text}, "
                    f"but LSMinimumSystemVersion is {declared_text}"
                )

    if not binary_count:
        raise ValueError(f"{app}: found no bundled Mach-O binaries")
    print(f"Checked {binary_count} bundled Mach-O binaries against LSMinimumSystemVersion {declared_text}.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path, help="Path to the packaged .app")
    args = parser.parse_args()
    try:
        check_bundle(args.app)
    except (OSError, ValueError) as error:
        parser.exit(1, f"macOS bundle minimum check failed: {error}\n")


if __name__ == "__main__":
    main()
