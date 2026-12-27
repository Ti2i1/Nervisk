"""Check the real local service, isolated CLI clients and a restored database."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import subprocess
import tempfile
import time

from service import DAEMON, call, cli, environment, launch_link, start, stop


def exercise(directory):
    proc, session = start(directory, "-profile", "small")
    try:
        port = session["web"].split(":")[-1]
        assert session["address"] != session["web"]
        assert cli(directory, "status")["polling"]["workers"] == 4
        assert cli(directory, "devices")["mode"] == "live"
        competing = subprocess.run([DAEMON, "-port", "0", "-data", directory],
                                   timeout=15, capture_output=True, env=environment())
        assert competing.returncode and b"owns this database" in competing.stderr
        for role in ("reader", "operator"):
            ticket = launch_link(session, reader=role == "reader").split("#ticket=")[1]
            saved = call(session, "session", {"ticket": ticket}, web=True, role="")
            assert saved["token"] == session[role]
            call(session, "session", {"ticket": ticket}, web=True, role="", expected=401)
            call(session, "stop", {"confirm": True}, role=role, expected=401)
        call(session, "backup", {}, web=True, expected=405)
        call(session, "watch/check", {"mode": "live"}, web=True, role="reader", expected=403)
        call(session, "threshold", {"mode": "demo", "port": "demo-0:1", "value": 73}, web=True)
        assert call(session, "audit?mode=demo")[0]["value"] == 73
        a = call(session, "targets", {"target": {"host": "127.0.0.1", "port": int(port),
                 "protocol": "tcp", "name": "Loopback test", "interval": 5}}, web=True)
        with ThreadPoolExecutor(max_workers=4) as pool:
            clients = [pool.submit(call, session, "state?mode=live", web=True, role="reader") for _ in range(8)]
            snapshot = Path(cli(directory, "backup"))
            assert all(any(d["id"] == a for d in c.result()["devices"]) for c in clients)
        assert snapshot.is_file()
        payload = snapshot.read_bytes()
        assert not any(session[k].encode() in payload for k in ("native", "operator", "reader"))
        mark = cli(directory, "status")["polling"]["committed"]
        # No client is connected during the next poll.
        time.sleep(6)
        assert cli(directory, "status")["polling"]["committed"] > mark
    finally:
        stop(proc, directory)
    cli(directory, "status", fail=True)
    proc, updated = start(directory, port=port)
    try:
        assert updated["native"] != session["native"] and updated["certificate"] != session["certificate"]
        assert call(session, "audit?mode=demo", web=True, role="reader")[0]["value"] == 73
        assert any(d["id"] == a for d in cli(directory, "devices")["devices"])
        assert call(updated, "remove", {"id": a})
    finally:
        stop(proc, directory)
    proc, rotated = start(directory, "-rotate-session", port=port)
    try:
        call(session, "state?mode=live", web=True, expected=401)
    finally:
        stop(proc, directory)

    recovered = directory.parent / "restored"
    assert Path(cli(recovered, "restore", str(snapshot))) == recovered
    cli(recovered, "restore", str(snapshot), fail=True)
    assert not (recovered / "control.json").exists()
    proc, isolated = start(recovered, "-no-web")
    try:
        assert not isolated.get("web")
        cli(recovered, "open", fail=True)
        assert any(d["id"] == a for d in cli(recovered, "devices")["devices"])
        call(isolated, "ticket", {"readOnly": True}, expected=404)
    finally:
        stop(proc, recovered)


def auto_start(directory):
    # The desktop and the CLI both call Launch.Ensure. A second launcher
    # attaches to the same process, even if both clients start at once.
    try:
        with ThreadPoolExecutor(max_workers=2) as pool:
            clients = [pool.submit(cli, directory, "start") for _ in range(2)]
            assert all(c.result()["status"] == "ok" for c in clients)
        descriptor = (directory / "control.json").read_bytes()
        assert cli(directory, "start")["status"] == "ok"
        assert descriptor == (directory / "control.json").read_bytes()
    finally:
        if (directory / "control.json").exists():
            cli(directory, "stop")
            deadline = time.monotonic() + 15
            while (directory / "metrics.db-wal").exists() and time.monotonic() < deadline:
                time.sleep(0.1)
            assert not (directory / "metrics.db-wal").exists()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as temp:
        exercise(Path(temp) / "original")
        auto_start(Path(temp) / "automatic")
    print("Service ownership, roles, polling, rotation and recovery passed")
