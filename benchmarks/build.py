"""Measure a Linux/amd64 build, using a private Go build cache and local modules."""
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import tempfile
import time

root = Path(__file__).resolve().parents[1]
with tempfile.TemporaryDirectory() as tmp:
    env = dict(os.environ, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0",
               GOCACHE=str(Path(tmp)/"cache"), GOPROXY="off", GOWORK="off")
    exe = Path(tmp)/"nova"
    times = []
    for i in range(6):
        exe.unlink(missing_ok=True)
        start = time.perf_counter()
        subprocess.run(["go", "build", "-o", exe, "."], cwd=root, env=env, check=True)
        times.append(round(time.perf_counter()-start, 4))
    print(json.dumps(dict(host=platform.system(), target="linux/amd64", cgo=False,
                          go=subprocess.check_output(["go", "version"], text=True).strip(),
                          empty_cache_s=times[0], warm_s=times[1:],
                          warm_median_s=statistics.median(times[1:]),
                          binary_bytes=exe.stat().st_size), indent=2))
