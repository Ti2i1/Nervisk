"""Package previously built binaries. Run from a clean Git worktree with Go and npm deps."""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tarfile
import zipfile


ROOT = Path(__file__).resolve().parents[1]
os.chdir(ROOT)


def run(*cmd):
    return subprocess.check_output(cmd, text=True, encoding="utf-8").strip()


def licenses(root, name):
    paths = sorted(p for p in root.iterdir()
                   if p.is_file() and p.name.lower().startswith(("licen", "copying", "notice")))
    if not paths:
        raise RuntimeError(f"No notice for {name} in {root}")
    return [f"\n--- {name} ({p.name}) ---\n\n" + p.read_text(encoding="utf-8", errors="replace") for p in paths]


def notices(binaries):
    """Include notices of the linked Go modules and frontend runtime packages."""
    result = licenses(Path(run("go", "env", "GOROOT")), "Go")
    dirs = dict(line.split(" ", 1) for line in run(
        "go", "list", "-m", "-f", "{{if .Dir}}{{.Path}} {{.Dir}}{{end}}", "all"
    ).splitlines() if " " in line)
    deps = {}
    for binary in binaries:
        for line in run("go", "version", "-m", str(binary)).splitlines():
            if line.startswith("\tdep\t"):
                _, _, name, version, *_ = line.split("\t")
                deps[name] = version
    for name in sorted(deps):
        result.extend(licenses(Path(dirs[name]), name + " " + deps[name]))
    for name in ("@fontsource-variable/inter", "@fontsource-variable/jetbrains-mono",
                 "@lucide/svelte", "svelte", "clsx", "esm-env", "devalue"):
        path = ROOT / "frontend" / "node_modules" / name
        if not path.exists():
            if name == "clsx":
                continue
            raise RuntimeError(name)
        version = json.loads((path / "package.json").read_text())["version"]
        result.extend(licenses(path, name + " " + version))
    return "\n".join(result)


def archive(pair, destination, revision):
    if pair not in {"windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64"}:
        raise ValueError("Unsupported target")
    windows = pair.startswith("windows")
    suffix = ".exe" if windows else ""
    folder = ROOT / "bin" / pair
    binaries = [folder / (command + suffix) for command in ("SteadyNet", "steadynetd", "steadyctl")]
    for binary in binaries:
        info = run("go", "version", "-m", str(binary)).splitlines()
        for key, value in zip(("GOOS", "GOARCH"), pair.split("-")):
            if not any(line.strip() == f"build\t{key}={value}" for line in info):
                raise ValueError(f"{binary.name} does not match {pair}")
    label = "Nervisk-0.2.0-dev-" + pair
    files = {f.name: f for f in binaries}
    for doc in ["QUICKSTART.md", "MANAGEMENT.md", "INTEGRATIONS.md", "openapi.yaml", "foundation/PROFILES.md"]:
        files["docs/" + doc] = ROOT / "docs" / doc
    extras = ["install-user.ps1"] if windows else ["install-user.sh", "steadynet.service", "icon.png"]
    for item in extras:
        files[item] = ROOT / "packaging" / item
    files["LICENSE"] = ROOT / "LICENSE"
    folder.mkdir(exist_ok=True, parents=True)
    (folder / "THIRD_PARTY.txt").write_text(notices(binaries), encoding="utf-8")
    (folder / "REVISION").write_text(revision + "\n")
    for item in ("THIRD_PARTY.txt", "REVISION"):
        files[item] = folder / item
    if windows:
        path = destination / (label + ".zip")
        with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
            for name, f in files.items():
                z.write(f, label + "/" + name)
        with zipfile.ZipFile(path) as z:
            assert z.testzip() is None
            for name, f in files.items():
                assert z.read(label + "/" + name) == f.read_bytes()
    else:
        path = destination / (label + ".tar.gz")
        with tarfile.open(path, "w:gz", compresslevel=6) as z:
            for name, f in files.items():
                info = z.gettarinfo(str(f), label + "/" + name)
                info.uid = info.gid = 0
                info.uname = info.gname = "root"
                info.mode = 0o755 if f in binaries or f.name == "install-user.sh" else 0o644
                with f.open("rb") as stream:
                    z.addfile(info, stream)
        with tarfile.open(path) as z:
            for name, f in files.items():
                assert z.extractfile(label + "/" + name).read() == f.read_bytes()
    print(path, path.stat().st_size)
    return path


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=ROOT / "bin" / "release")
    parser.add_argument("pairs", nargs="*")
    args = parser.parse_args()
    args.out.mkdir(exist_ok=True, parents=True)
    if run("git", "status", "--porcelain"):
        raise SystemExit("Commit changes before packaging.")
    revision = run("git", "rev-parse", "HEAD")
    paths = [archive(pair, args.out, revision) for pair in (
        args.pairs or ("windows-amd64", "linux-amd64", "windows-arm64", "linux-arm64"))]
    src = args.out / "Nervisk-source.zip"
    run("git", "archive", "--prefix=Nervisk/", "--format=zip", "-o", str(src), "HEAD")
    paths.append(src)
    sums = "".join(digest(path) + "  " + path.name + "\n" for path in paths)
    (args.out / "SHA256SUMS").write_text(sums)


if __name__ == "__main__":
    main()
