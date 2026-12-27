"""Exercise the production monitor with synthetic data and emit JSON lines."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
# Devices, ports per device, seconds between checks, NetFlow v5 datagrams/s.
MATRIX = [(0, 0, 5, 0), (10, 8, 5, 10), (100, 24, 5, 100),
          (256, 48, 10, 500), (1000, 8, 5, 1000)]


def run(binary, scenario, seconds):
    values = dict(zip(("DEVICES", "PORTS", "INTERVAL", "FLOWS"), scenario))
    values["SECONDS"] = seconds
    env = os.environ.copy()
    env.setdefault("GOMAXPROCS", "4")
    env.update({"SN_LAB_" + k: str(v) for k, v in values.items()})
    args = [binary, "-test.run", "^TestLoadScenario$", "-test.v",
            "-test.timeout", f"{seconds + 180}s"]
    complete = False
    with subprocess.Popen(args, cwd=ROOT, env=env, text=True,
                          stdout=subprocess.PIPE) as test:
        for line in test.stdout:
            if line.startswith("SN_RESULT "):
                result = json.loads(line[10:])
                print(json.dumps(result, separators=(",", ":")), flush=True)
                complete = result["stage"] == "complete"
            else:
                print(line.rstrip(), file=sys.stderr, flush=True)
        if test.wait() or not complete:
            raise SystemExit("Load test did not complete successfully")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--seconds", type=int, default=16,
                        help="per scenario, 2 to 259200 seconds")
    parser.add_argument("--case", nargs=4, type=int,
                        metavar=("DEVICES", "PORTS", "INTERVAL", "FLOWS"),
                        help="run a single custom scenario")
    options = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="steadynet-lab-") as folder:
        binary = Path(folder) / "load.test.exe"
        subprocess.run(["go", "test", "-c", "-o", binary, "./internal/monitor"],
                       cwd=ROOT, check=True)
        for scenario in [options.case] if options.case else MATRIX:
            run(binary, scenario, options.seconds)


if __name__ == "__main__":
    main()
