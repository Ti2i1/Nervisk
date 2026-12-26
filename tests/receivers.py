"""Exercise the packaged daemon against synthetic loopback exports. No external traffic."""
import json
from pathlib import Path
import socket
import struct
import subprocess
import sys
import tempfile
import time
from urllib.request import Request, urlopen

BINARY = Path(__file__).resolve().parents[1] / "bin" / (
    "steadynetd.exe" if sys.platform == "win32" else "steadynetd"
)


def eventually(fetch, ready):
    deadline = time.monotonic() + 8
    while time.monotonic() < deadline:
        value = fetch()
        if ready(value):
            return value
        time.sleep(0.05)
    raise AssertionError("Expected local receiver update did not arrive")


def run(directory):
    args = [str(BINARY), "-port", "0", "-data", directory, "-flows", "127.0.0.1:0",
            "-exporters", "127.0.0.1", "-syslog", "127.0.0.1:0", "-event-sources", "127.0.0.1"]
    proc = subprocess.Popen(args, stdout=subprocess.PIPE, text=True)
    try:
        base, token = proc.stdout.readline().strip().split()[-1].split("/#token=")

        def get(route):
            request = Request(base + "/api/v1/" + route, headers={"Authorization": "Bearer " + token})
            with urlopen(request, timeout=5) as response:
                return json.load(response)

        def live():
            return get("flows?mode=live&minutes=5")

        initial = eventually(live, lambda r: r["enabled"])
        assert initial["total"]["records"] == 0
        addr, port = initial["bind"].rsplit(":", 1)
        assert addr == "127.0.0.1"
        # NetFlow v5, one TCP record from 192.0.2.3 to 198.51.100.40
        packet = struct.pack("!HH20x4s4s8xII8xHH2xB9x", 5, 1, socket.inet_aton("192.0.2.3"),
                             socket.inet_aton("198.51.100.40"), 12, 3600, 12345, 443, 6)
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sender:
            sender.sendto(packet, (addr, int(port)))
        result = eventually(live, lambda r: r["total"]["records"] > 0)
        assert result["total"]["bytes"] == 3600
        assert result["ports"][0]["name"] == "TCP / 443"
        assert result["sources"][0]["name"] == "192.0.2.3"
        assert result["destinations"][0]["name"] == "198.51.100.40"
        demo = get("flows?mode=demo&minutes=5")
        assert "127.0.0.1" not in demo["exporters"]
        assert demo["total"]["records"] == 120

        def journal():
            return get("events?mode=live&kind=syslog&severity=5")

        before = eventually(journal, lambda r: r["syslog"]["active"])
        host, port = before["syslog"]["address"].rsplit(":", 1)
        assert host == "127.0.0.1"
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sender:
            sender.sendto(b"<36>1 - test-router syslogd - WARN - Fan alert", (host, int(port)))
        event = eventually(journal, lambda r: len(r["items"]) == 1)["items"][0]
        assert event["source"] == "127.0.0.1"
        assert event["message"] == "Fan alert" and event["severity"] == 4
    finally:
        proc.terminate()
        proc.wait(timeout=10)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        run(directory)
    print("Loopback receivers passed")
