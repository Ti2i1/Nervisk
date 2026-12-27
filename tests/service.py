"""Isolated test helpers. Never print a session, authorization header or link."""
import base64
import http.client
import json
import os
from pathlib import Path
import ssl
import subprocess


ROOT = Path(__file__).resolve().parents[1]
BIN = ROOT / "bin"
SUFFIX = ".exe" if os.name == "nt" else ""
CTL = BIN / ("steadyctl" + SUFFIX)
DAEMON = BIN / ("steadynetd" + SUFFIX)


def environment():
    return {k: v for k, v in os.environ.items() if not k.startswith("STEADYNET_")}


def cli(directory, *args, fail=False):
    result = subprocess.run([CTL, "-data", str(directory), *args], capture_output=True,
                            timeout=30, env=environment(), text=True)
    if fail:
        assert result.returncode != 0 and not result.stdout
        return
    assert result.returncode == 0, (args[0], result.stderr)
    return json.loads(result.stdout)


def ready(proc, directory):
    line = proc.stdout.readline()
    assert "SteadyNet service ready." in line and "#" not in line
    session = json.loads((Path(directory) / "control.json").read_text())
    for key in ("native", "operator", "reader"):
        if key in session:
            assert session[key] and session[key] not in line
    return session


def console(proc, directory):
    session = ready(proc, directory)
    return "http://" + session["web"], session["operator"]


def start(directory, *arguments, port=0):
    proc = subprocess.Popen([DAEMON, "-port", str(port), "-data", str(directory), *arguments],
                            env=environment(), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        return proc, ready(proc, directory)
    except BaseException:
        proc.terminate()
        proc.wait(timeout=10)
        raise


def call(session, route, payload=None, *, web=False, role=None, expected=200):
    if web:
        conn = http.client.HTTPConnection(session["web"], timeout=8)
    else:
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        ctx.minimum_version = ssl.TLSVersion.TLSv1_3
        ctx.load_verify_locations(cadata=ssl.DER_cert_to_PEM_cert(base64.b64decode(session["certificate"])))
        conn = http.client.HTTPSConnection(session["address"], context=ctx, timeout=8)
    headers = {"Content-Type": "application/json"}
    if role is None:
        role = "operator" if web else "native"
    if role:
        headers["Authorization"] = "Bearer " + session[role]
    body = json.dumps(payload) if payload is not None else None
    try:
        conn.request("POST" if body else "GET", "/api/v1/" + route, body, headers)
        res = conn.getresponse()
        assert res.status == expected, (route, res.status, expected)
        if expected == 200:
            return json.load(res)
        res.read()
    finally:
        conn.close()


def launch_link(session, *, reader=False):
    return call(session, "ticket", {"readOnly": reader})


def stop(proc, directory):
    try:
        if proc.poll() is None:
            assert cli(directory, "stop") is True
        assert proc.wait(timeout=22) == 0
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)
