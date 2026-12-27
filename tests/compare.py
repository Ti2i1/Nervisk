"""Build a Markdown before/after table from two completed load.py matrices."""
import argparse
import json
import sys
from pathlib import Path

FIELDS = ["devices", "ports", "intervalS", "flowsPerS"]


def read(path):
    scenarios = {}
    for line in path.read_text(encoding="utf-8-sig").splitlines():
        if not line.strip():
            continue
        data = json.loads(line)
        if data.get("stage") != "complete":
            continue
        scenario = tuple(data[k] for k in FIELDS)
        if scenario in scenarios:
            raise ValueError(f"{path} contains duplicate result for {scenario}")
        if (data["elapsedS"] <= 0 or data["unique"] != data["devices"]
                or data["queries"] < 1 or data["errors"]):
            raise ValueError(f"{path} contains an incomplete or failed scenario {scenario}")
        if data["flowGap"] != data["flowSent"] - data["flowReceived"]:
            raise ValueError(f"{path} has inconsistent flow counters for {scenario}")
        scenarios[scenario] = data
    if not scenarios:
        raise ValueError(f"{path} has no completed cases")
    return scenarios


def values(row):
    return [f'{row["peakRSS"] / 2**20:.1f}', f'{row["cpuSeconds"] / row["elapsedS"]:.3f}',
            row["peakGoroutines"], f'{row["dbGrowth"] / 1024:.0f}', row["queryP95ms"],
            row["pollDelayP95ms"], row["queuePeak"], row["flowGap"], row["reopenMs"]]


def table(before, after):
    if before.keys() != after.keys():
        raise ValueError("Both runs must contain the same scenarios")
    fields = ["Targets", "Ports each", "Interval s", "Flows/s", "RSS MiB", "CPU cores",
              "Goroutines", "DB KiB", "JSON p95 ms", "Delay p95 ms", "Queue", "Flow gap", "Reopen ms"]

    def row(items):
        return "| " + " | ".join(map(str, items)) + " |"

    yield row(fields)
    yield row(["---:"] * len(fields))
    for scenario in sorted(before):
        a, b = before[scenario], after[scenario]
        if abs(a["elapsedS"] - b["elapsedS"]) > max(1, a["elapsedS"] * 0.05):
            raise ValueError(f"Different durations for {scenario}")
        yield row([*scenario, *(f"{x} → {y}" for x, y in zip(values(a), values(b)))])


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    parser.add_argument("--check", type=Path, help="verify the generated table in a report")
    args = parser.parse_args()
    report = "\n".join(table(read(args.before), read(args.after)))
    if args.check:
        if report not in args.check.read_text(encoding="utf-8"):
            raise SystemExit("Report table differs from recorded counters")
        print("Verified measurement table")
    else:
        print(report)
