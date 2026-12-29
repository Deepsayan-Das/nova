"""Render a Markdown summary from independent Linux timing and RSS samples."""
import json
import statistics
import sys
from pathlib import Path

def read(path):
    return json.loads(Path(path).read_text(encoding="utf-8-sig"))

def report(timing, memory):
    results = timing["results"]
    peaks = memory["peak_kib"]
    if results.keys() != peaks.keys():
        raise ValueError("Use identical fixture selections for time and memory")
    print(f'{timing["rounds"]} timed rounds and {memory["rounds"]} separate memory rounds per operation.\n')
    print("| Operation | Median ms | P95 ms | Mean CPU ms | CPU % | Median peak MiB | Ops/s |")
    print("|---|---:|---:|---:|---:|---:|---:|")
    for name, row in sorted(results.items()):
        if len(row["Samples"]) != timing["rounds"] or len(peaks[name]) != memory["rounds"]:
            raise ValueError("Incomplete samples for " + name)
        rss = statistics.median(peaks[name])/1024
        print(f'| {name} | {row["MedianMS"]:.2f} | {row["P95MS"]:.2f} | '
              f'{row["MeanCPUMS"]:.2f} | {row["CorePercent"]:.1f} | {rss:.2f} | {row["OpsPerSec"]:.2f} |')
    if "wrapped" in results:
        pairs = zip(results["wrapped"]["Samples"], results["direct"]["Samples"])
        delta = [a["WallMS"] - b["WallMS"] for a,b in pairs]
        print(f"\nMedian paired Podman difference (wrapped minus direct) was {statistics.median(delta):+.2f} ms. "
              f"Nova took longer in {sum(x>0 for x in delta)} of {len(delta)} pairs.")

if __name__ == "__main__":
    report(read(sys.argv[1]), read(sys.argv[2]))
