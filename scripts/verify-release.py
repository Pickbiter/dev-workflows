#!/usr/bin/env python3
"""Verify local packages. With --online, also compare the public GitHub assets."""

import argparse
from hashlib import sha256
from pathlib import Path
from urllib.request import urlopen

from release_assets import DOWNLOAD, ROOT, TAG, TARGETS, VERSION, filename, require, verify


def check_online(directory, fetch=urlopen):
    with fetch(TAG, timeout=30) as response:
        require(response.status == 200, f"{TAG} unavailable")
    for name in ["SHA256SUMS", *(filename(*target) for target in TARGETS)]:
        local = (directory / name).read_bytes()
        with fetch(DOWNLOAD + name, timeout=90) as response:
            require(response.status == 200 and sha256(response.read(len(local) + 1)).digest() == sha256(local).digest(),
                    f"remote content differs for {name}")



def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", type=Path, default=ROOT / "dist" / VERSION)
    parser.add_argument("--online", action="store_true", help="Read the published tag and assets without credentials")
    args = parser.parse_args()
    verify(args.directory)
    print(f"Local OK · {VERSION} · {len(TARGETS)} ZIP · SHA256SUMS")
    if args.online:
        check_online(args.directory)
        print("GitHub OK · tag · 6 ZIP · SHA256SUMS")


if __name__ == "__main__":
    main()
