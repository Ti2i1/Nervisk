"""Exercise the built service with disposable device and console credentials."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
from urllib.error import HTTPError
from urllib.request import Request, urlopen

BINARY = Path(__file__).resolve().parents[1] / "bin" / (
    "steadynetd.exe" if os.name == "nt" else "steadynetd"
)


def request(base, route, key, payload=None, expected=200):
    data = None if payload is None else json.dumps(payload).encode()
    headers = {"Authorization": "Bearer " + key, "Content-Type": "application/json"}
    req = Request(base + "/api/v1/" + route, headers=headers, data=data)
    try:
        with urlopen(req, timeout=5) as response:
            assert response.status == expected, route
            return json.load(response)
    except HTTPError as error:
        assert error.code == expected, (route, error.code, expected)
        error.close()


def run(directory):
    env = {k: v for k, v in os.environ.items() if not k.startswith("STEADYNET_")}
    sender, reader = [
        subprocess.check_output([BINARY, "-generate-key"], env=env, text=True).strip()
        for _ in range(2)
    ]
    assert len(sender) == len(reader) == 43 and sender != reader
    env.update(STEADYNET_DEVICE_ROOM1_KEY=sender, STEADYNET_STATUS_KEY=reader)
    args = [BINARY, "-port", "0", "-data", directory, "-api", "127.0.0.1:0",
            "-api-devices", "room1"]
    proc = subprocess.Popen(args, env=env, stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, text=True)
    try:
        line = proc.stderr.readline()
        assert "Device API listening on 127.0.0.1:" in line, line
        device = "http://" + line.split("listening on ")[1].split()[0]
        console, session = proc.stdout.readline().strip().split()[-1].split("/#token=")
        sample = {"temperatureC": 22.6, "humidityPct": 47, "rssiDbm": -56}
        request(console, "state?mode=live", sender, expected=401)
        request(device, "status", session, expected=401)
        request(device, "telemetry", reader, sample, 403)
        request(device, "analyze", sender, {}, 404)
        request(device, "telemetry", sender, {"id": "other", **sample}, 400)
        report = request(device, "telemetry", sender, sample)
        assert report["mode"] == "live" and report["version"] == 1
        assert report["devices"] == 2 and "room1" not in json.dumps(report)
        assert request(device, "status", reader)["online"] == report["online"]
        request(device, "telemetry", sender, sample, 429)
        state = request(console, "state?mode=live", session)
        node = next(d for d in state["devices"] if d["id"] == "push-room1")
        assert {s["id"]: s["value"] for s in node["sensors"]} == sample
        trend = request(console, "trend?mode=live&device=push-room1&metric=temperatureC&hours=3", session)
        assert trend["points"][-1]["mean"] == sample["temperatureC"]
    finally:
        proc.terminate()
        proc.wait(timeout=10)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as temp:
        run(temp)
    print("Device API passed")
