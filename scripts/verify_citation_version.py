"""Check the release version recorded in this repository's citation file."""

import argparse
from pathlib import Path
import re


def verify_citation_version(path: Path, tag: str) -> None:
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError(f"Expected a release version such as v1.2.3, got {tag!r}")

    version = tag[1:]
    version_lines = [
        line for line in path.read_text(encoding="utf-8-sig").splitlines()
        if re.match(r"^version[ \t]*:", line)
    ]
    if len(version_lines) != 1:
        raise ValueError(f"{path} must contain one top-level version field")

    scalar = re.escape(version)
    values = rf"""(?:{scalar}|"{scalar}"|'{scalar}')"""
    if not re.fullmatch(rf"version[ \t]*:[ \t]*{values}(?:[ \t]+#.*)?[ \t]*", version_lines[0]):
        raise ValueError(f"{path} must record version {version} for {tag}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("citation", type=Path)
    parser.add_argument("tag")
    args = parser.parse_args()
    try:
        verify_citation_version(args.citation, args.tag)
    except (OSError, UnicodeError, ValueError) as exc:
        parser.exit(1, f"{exc}\n")
    print(f"{args.citation} matches {args.tag}")


if __name__ == "__main__":
    main()
