"""Collect isolated native and browser runs and print per-action percentiles."""
import csv
import math
import os
from pathlib import Path
import signal
import statistics
import subprocess
import sys
import tempfile


def measure(command, log):
    with log.open("w") as output:
        proc = subprocess.Popen(command, stdout=output, start_new_session=True)
        try:
            status = proc.wait(timeout=150)
            if status:
                raise RuntimeError(f"{command[0]} exited with {status}")
            try:
                os.killpg(proc.pid, 0)
            except ProcessLookupError:
                return
            raise RuntimeError(f"workers survived {command[0]}")
        finally:
            try:
                os.killpg(proc.pid, signal.SIGTERM)
                proc.wait(timeout=5)
            except ProcessLookupError:
                pass
            finally:
                try:
                    os.killpg(proc.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                proc.wait()


def percentile(values, pct):
    return sorted(values)[math.ceil(len(values) * pct) - 1]


def read_samples(paths):
    samples = {}
    labels = None
    for path in paths:
        lines = path.read_text().splitlines()
        header = next(i for i, line in enumerate(lines) if line.startswith("scenario,"))
        rows = [row for row in csv.DictReader(lines[header:]) if row.get("layout_ms")]
        actions = [row["scenario"] for row in rows]
        if not actions or actions[-1] != "tab-switch" or len(set(actions)) != len(actions):
            raise ValueError(f"incomplete run in {path}")
        if labels is not None and actions != labels:
            raise ValueError(f"scenario sequence changed in {path}")
        labels = actions
        for row in rows:
            samples.setdefault(row.pop("scenario"), []).append({k: float(v) for k, v in row.items()})
    return samples


def summary(platform, paths):
    print(f"\n{platform} ({len(paths)} runs), milliseconds and MiB")
    print("| Action | Wall p50 | Wall p95 | Frame p50 | Frame p95 | Layout p50 | Draw p50 | Alloc MiB | Alloc count | Max RSS MiB |")
    print("|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|")
    for name, rows in read_samples(paths).items():
        def values(key):
            return [r[key] for r in rows]
        native = platform == "native"
        wall = values("frame_ms" if native else "wall_ms")
        frame = values("frame_ms" if native else "longest_frame_ms")
        rss = values("peak_rss_bytes" if native else "renderer_rss_bytes")
        metrics = [statistics.median(wall), percentile(wall,.95), statistics.median(frame),
                   percentile(frame,.95), statistics.median(values("layout_ms")),
                   statistics.median(values("draw_ms")), statistics.median(values("alloc_bytes")) / 2**20]
        print("|", name, "|", " | ".join(f"{n:.1f}" for n in metrics),
              f"| {statistics.median(values('allocs')):,.0f} | {max(rss)/2**20:.0f} |")


if __name__ == "__main__":
    perf = Path(sys.argv[1]).resolve()
    count = int(sys.argv[2])
    if count < 1:
        sys.exit("RUNS must be positive")
    def interrupted(signum, frame):
        raise SystemExit(128 + signum)
    signal.signal(signal.SIGTERM, interrupted)
    dest = Path(tempfile.mkdtemp(prefix="samples-", dir=perf))
    print(f"Samples in {dest}", flush=True)
    for platform, command in [
        ("native", [perf/"window", perf/"corpus"]),
        ("browser", ["node", "internal/perf/testdata/browser.mjs", perf]),
    ]:
        paths = []
        for i in range(count):
            paths.append(dest/f"{platform}-{i+1}.csv")
            measure(command, paths[-1])
        summary(platform, paths)
