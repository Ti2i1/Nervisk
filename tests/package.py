"""Verify a freshly built archive and install it into a throwaway user profile."""
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import zipfile


def unpack(archive, work):
    if archive.suffix == ".zip":
        with zipfile.ZipFile(archive) as source:
            assert all((work / name).resolve().is_relative_to(work.resolve()) for name in source.namelist())
            source.extractall(work)
    else:
        with tarfile.open(archive, "r:gz") as source:
            source.extractall(work, filter="data")
    folder, = work.iterdir()
    return folder


def test(archive):
    windows = os.name == "nt"
    suffix = ".exe" if windows else ""
    env = {k: v for k, v in os.environ.items() if not k.startswith("STEADYNET_")}
    with tempfile.TemporaryDirectory(prefix="SteadyNet test ") as directory:
        root = Path(directory)
        folder = unpack(archive, root)
        revision = (folder / "REVISION").read_text().strip()
        assert re.fullmatch("[0-9a-f]{40}", revision)
        label = "0.2.0-dev-" + revision[:10]
        if windows:
            install = root / "Programs"
            shortcuts = root / "Start Menu"
            shortcut = shortcuts / ("Nervisk " + label + ".lnk")
            command = ["powershell.exe", "-NoProfile", "-File", str(folder / "install-user.ps1"),
                       "-InstallRoot", str(install), "-ShortcutDirectory", str(shortcuts)]
        else:
            env.update(HOME=str(root), XDG_DATA_HOME=str(root / "data"))
            install = root / ".local/share/SteadyNet"
            shortcut = root / "data/applications" / ("steadynet-" + label + ".desktop")
            command = ["sh", str(folder / "install-user.sh")]
        subprocess.run(command, env=env, check=True, timeout=30)
        dest = install / label
        assert shortcut.is_file()
        if not windows:
            assert f'Name=Nervisk {label}' in shortcut.read_text()
            assert f'Exec="{dest}/SteadyNet"' in shortcut.read_text()
            assert label in (dest / "steadynet.service").read_text()
        for binary in ["SteadyNet", "steadynetd", "steadyctl"]:
            name = binary + suffix
            def digest(path):
                with path.open("rb") as stream:
                    return hashlib.file_digest(stream, "sha256").digest()
            assert digest(folder / name) == digest(dest / name)
        marker = dest / "REVISION"
        marker.write_text("test file")
        assert subprocess.run(command, env=env, capture_output=True, timeout=30).returncode != 0
        assert marker.read_text() == "test file"
        assert not any(root.rglob("metrics.db"))
        result = subprocess.run([dest / ("steadyctl" + suffix), "--help"],
                                capture_output=True, check=True, env=env, timeout=15)
        assert b"restore" in result.stdout
        print("Verified archive, private installation, CLI and overwrite protection")


if __name__ == "__main__":
    test(Path(sys.argv[1]).resolve())
