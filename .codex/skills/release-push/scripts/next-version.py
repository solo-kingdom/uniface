#!/usr/bin/env python3
"""Suggest the next semver version for the Uniface monorepo.

Reads `git tag -l`, finds the highest existing version across both root
(`vX.Y.Z`) and submodule (`<path>/vX.Y.Z`) tags, then bumps it.

Usage:
    next-version.py                       # auto-detect, bump patch
    next-version.py --bump minor          # auto-detect, bump minor
    next-version.py --bump major
    next-version.py v0.3.0                # print explicit version (validated)

Pre-release tags (`v1.2.0-rc.1`) match but the prerelease suffix is dropped
on bump — matches semver convention that a release leaves prerelease.
"""

from __future__ import annotations

import argparse
import re
import subprocess
import sys

SEMVER_RE = re.compile(
    r"^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.]+))?$"
)


def list_tags() -> list:
    out = subprocess.check_output(
        ["git", "tag", "-l"], text=True, cwd="."
    )
    return [t.strip() for t in out.splitlines() if t.strip()]


def highest_semver(tags):
    best = (0, 0, 0)
    for tag in tags:
        # match both root ("vX.Y.Z") and submodule ("path/vX.Y.Z")
        tail = tag.rsplit("/v", 1)[-1] if "/v" in tag else tag.lstrip("v")
        candidate = "v" + tail
        m = SEMVER_RE.match(candidate)
        if m:
            v = tuple(int(x) for x in m.groups()[:3])
            if v > best:
                best = v
    return best


def bump(v, kind):
    major, minor, patch = v
    if kind == "major":
        return (major + 1, 0, 0)
    if kind == "minor":
        return (major, minor + 1, 0)
    return (major, minor, patch + 1)


def format_version(v, prefix="v"):
    return f"{prefix}{v[0]}.{v[1]}.{v[2]}"


def main():
    p = argparse.ArgumentParser(
        description="Suggest the next semver version for this repo."
    )
    p.add_argument(
        "explicit",
        nargs="?",
        default=None,
        help="Use an explicit version (validated against semver).",
    )
    p.add_argument(
        "--bump",
        choices=["patch", "minor", "major"],
        default="patch",
        help="Bump kind when auto-detecting (default: patch).",
    )
    args = p.parse_args()

    if args.explicit is not None:
        normalized = args.explicit
        if not normalized.startswith("v"):
            normalized = "v" + normalized
        m = SEMVER_RE.match(normalized)
        if not m:
            print(f"Invalid version: {args.explicit}", file=sys.stderr)
            return 1
        print(normalized)
        return 0

    tags = list_tags()
    highest = highest_semver(tags)
    if highest == (0, 0, 0):
        print("No semver tags found in repo.", file=sys.stderr)
        return 1

    next_v = bump(highest, args.bump)
    print(format_version(next_v))
    return 0


if __name__ == "__main__":
    sys.exit(main())
