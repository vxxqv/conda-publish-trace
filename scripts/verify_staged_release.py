"""Run the native acceptance checks on one archive from a staging artifact."""

import argparse
import bz2
import hashlib
import json
from pathlib import Path
import platform
import re
import shutil
import subprocess
import tarfile
import tempfile
import zipfile


TOOL = "conda-publish-trace"
TARGETS = tuple(f"{os}-{arch}" for os in ("linux", "darwin", "windows") for arch in ("amd64", "arm64"))
SAMPLE = Path(__file__).resolve().parents[1] / "examples" / "table-contract-check.sample-repodata.json"
FILENAME = "table-contract-check-0.3.0-pyh5ded981_0.conda"


def sha256(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source, "sha256").hexdigest()


def verify_hashes(dist, archive, source_commit):
    manifest = {}
    for line in (dist / "SHA256SUMS.txt").read_text(encoding="ascii").splitlines():
        entry = re.fullmatch(r"([a-f0-9]{64}) [ *]([a-zA-Z0-9_.-]+)", line)
        if not entry or entry[2] in manifest:
            raise ValueError("invalid or repeated entry in SHA256SUMS.txt")
        manifest[entry[2]] = entry[1]
    for name in ("SOURCE_COMMIT.txt", archive.name):
        if manifest.get(name) != sha256(dist / name):
            raise ValueError(f"checksum mismatch for {name}")
    if (dist / "SOURCE_COMMIT.txt").read_bytes() != f"{source_commit}\n".encode("ascii"):
        raise ValueError("staged SOURCE_COMMIT.txt disagrees with the workflow commit")


def unpack_binary(archive, executable):
    required = {executable.name, "LICENSE", "README.md"}
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as package:
            names = package.namelist()
            if len(names) != len(required) or set(names) != required:
                raise ValueError("unexpected ZIP archive members")
            with package.open(executable.name) as source, executable.open("xb") as target:
                shutil.copyfileobj(source, target)
    else:
        with tarfile.open(archive, "r:gz") as package:
            members = package.getmembers()
            if (
                len(members) != len(required)
                or {member.name for member in members} != required
                or any(not member.isfile() for member in members)
            ):
                raise ValueError("unexpected tar archive members")
            with package.extractfile(executable.name) as source, executable.open("xb") as target:
                shutil.copyfileobj(source, target)
        executable.chmod(0o700)


def run(executable, arguments, exit_code):
    result = subprocess.run(
        [executable, *arguments], capture_output=True, text=True, encoding="utf-8", timeout=30,
    )
    if result.returncode != exit_code:
        raise ValueError(f"{arguments[0]} returned {result.returncode}, expected {exit_code}: {result.stderr.strip()}")
    return result.stdout


def inspect_index(executable, snapshot, exit_code, *options):
    arguments = [
        "--index-only", "--channel", "conda-forge", "--package", "table-contract-check",
        "--version", "0.3.0", "--subdir", "noarch", "--file", FILENAME,
        "--index", snapshot, "--require", "index", "--format", "json", *options,
    ]
    return run(executable, arguments, exit_code)


def check_snapshot(executable, snapshot, status, exit_code):
    receipt = json.loads(inspect_index(executable, snapshot, exit_code))
    if (
        receipt["schemaVersion"] != 1
        or receipt["target"]["filename"] != FILENAME
        or receipt["registry"]["status"] != "unchecked"
        or receipt["channel"]["status"] != "unchecked"
        or receipt["index"]["status"] != status
        or receipt["index"]["snapshot"] != snapshot.name
        or receipt["index"]["snapshotSHA256"] != sha256(snapshot)
    ):
        raise ValueError(f"unexpected {status} index-only receipt")


def accept(dist, version, target, source_commit):
    system, arch = target.split("-")
    native_arch = {"amd64": {"amd64", "x86_64"}, "arm64": {"aarch64", "arm64"}}[arch]
    if system != platform.system().lower() or platform.machine().lower() not in native_arch:
        raise ValueError(f"{target} acceptance requires a native runner")
    windows = system == "windows"
    extension = ".zip" if windows else ".tar.gz"
    archive = dist / f"{TOOL}-{version}-{target}{extension}"
    verify_hashes(dist, archive, source_commit)
    with tempfile.TemporaryDirectory(prefix=f"{TOOL}-") as directory:
        executable = Path(directory) / (TOOL + (".exe" if windows else ""))
        unpack_binary(archive, executable)
        if run(executable, ["version"], 0).splitlines() != [f"{TOOL} {version[1:]}"]:
            raise ValueError("binary version disagrees with the staged version")
        check_snapshot(executable, SAMPLE, "observed", 0)
        compressed = Path(directory) / "sample.json.bz2"
        compressed.write_bytes(bz2.compress(SAMPLE.read_bytes()))
        check_snapshot(executable, compressed, "observed", 0)
        truncated = Path(directory) / "truncated.json.bz2"
        truncated.write_bytes(compressed.read_bytes()[:-4])
        if inspect_index(executable, truncated, 2):
            raise ValueError("truncated index produced a receipt")
        expanded = Path(directory) / "expanded.json.bz2"
        expanded.write_bytes(bz2.compress(SAMPLE.read_bytes() + b" " * (1 << 20)))
        if inspect_index(executable, expanded, 2, "--index-max-mib", "1"):
            raise ValueError("oversized decoded index produced a receipt")
        check_snapshot(executable, expanded, "observed", 0)
        absent = Path(directory) / "absent.json"
        absent.write_text('{"info":{"subdir":"noarch"},"packages":{},"packages.conda":{}}\n', encoding="utf-8")
        check_snapshot(executable, absent, "not_seen", 1)
        inspect_index(executable, absent.with_name("nonexistent.json"), 2)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path)
    parser.add_argument("version")
    parser.add_argument("target", choices=TARGETS)
    parser.add_argument("source_commit")
    args = parser.parse_args()
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", args.version):
        parser.error("version must be in vX.Y.Z form")
    if not re.fullmatch(r"[a-f0-9]{40}", args.source_commit):
        parser.error("source commit must be a full Git SHA")
    try:
        accept(args.dist, args.version, args.target, args.source_commit)
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError, tarfile.TarError, zipfile.BadZipFile) as error:
        parser.exit(1, f"Release acceptance failed: {error}\n")
    print(f"{args.target}: checked {args.source_commit}, verified archive SHA and version, offline exits 0/1/2 passed")


if __name__ == "__main__":
    main()
