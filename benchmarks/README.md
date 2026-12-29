# Nova performance measurements

The post-P3 CLI from c8273e8 returned its version in **2.21 ms median** and scaffolded a Go CLI in **4.86 ms median**. These are warm local process measurements on one machine. The v35 ISO predates P3.

## Linux process measurements

Ubuntu WSL on an Intel Core i3-1115G4, four logical CPUs, about 3.7 GiB guest RAM. The executable was built with Go 1.23.4, linux/amd64 and CGO disabled. Fixtures lived on the Linux filesystem. The primary run used `PATH=/usr/local/go/bin:/usr/bin:/bin`, Git 2.43.0 and rootless Podman 4.9.3. No running containers were observed at setup.

51 timed rounds and 11 separate memory rounds per operation.

| Operation | Median ms | P95 ms | Mean CPU ms | CPU % | Median peak MiB | Ops/s |
|---|---:|---:|---:|---:|---:|---:|
| clean | 8.01 | 13.19 | 8.33 | 99.9 | 5.75 | 119.89 |
| detect | 2.33 | 4.93 | 3.02 | 96.1 | 5.75 | 318.04 |
| dev_preview | 2.47 | 5.01 | 2.69 | 94.7 | 5.34 | 351.71 |
| direct | 48.46 | 83.20 | 42.90 | 80.2 | 37.78 | 18.70 |
| git_archive | 13.05 | 25.08 | 12.45 | 88.8 | 4.79 | 71.38 |
| go_download | 3.11 | 5.85 | 3.45 | 98.1 | 9.04 | 284.20 |
| help | 2.09 | 5.24 | 2.35 | 80.5 | 5.34 | 343.29 |
| onboard | 5.82 | 13.10 | 6.85 | 97.7 | 8.92 | 142.48 |
| plan | 2.25 | 5.50 | 2.71 | 97.8 | 5.75 | 360.27 |
| ports | 59.78 | 104.93 | 50.56 | 76.7 | 37.88 | 15.17 |
| preview | 6.17 | 13.59 | 6.96 | 99.8 | 5.62 | 143.50 |
| resources | 6.51 | 13.74 | 6.64 | 88.1 | 5.50 | 132.72 |
| scaffold | 4.86 | 8.70 | 5.54 | 102.6 | 6.00 | 185.16 |
| snapshot | 19.62 | 30.64 | 19.63 | 93.0 | 5.62 | 47.39 |
| version | 2.21 | 4.82 | 2.53 | 97.2 | 5.34 | 385.08 |
| wrapped | 52.03 | 102.16 | 46.77 | 83.8 | 37.70 | 17.91 |

Median paired Podman difference (wrapped minus direct) was +8.92 ms. Nova took longer in 30 of 51 pairs.

The difference between the two separate medians is 3.57 ms. Pairing takes each round's difference first, then its median. Order alternated to reduce bias. The variation does not support a fixed overhead claim.

### What ran

- **version**, **help**, **resources** and **ports** run `--version`, `--help`, `system resources --json` and `ports --json`. Startup here includes argument handling, output and process exit.
- **scaffold** runs `project init demo --lang go --template cli --git=false --non-interactive` in a fresh directory. Its rate represents serial scaffold operations without Git initialization.
- **detect** uses `project adopt --dry-run --json` on a minimal Go module. **plan** previews onboarding. **onboard** applies it, writes metadata and runs Go with no external dependencies. **go_download** times the underlying `go mod download` separately. **dev_preview** previews launch without running the application.
- **git_archive** writes a ZIP directly with Git. **snapshot** uses Nova on the same HEAD with 100 compressible 10 KiB files and .gitignore. **preview** and **clean** enumerate then delete 100 ignored 1 KiB files under .pytest_cache. Only test-created files are removed. Fixed ordering can warm filesystem caches.
- **direct** runs `podman ps --format json`. **wrapped** uses `nova container ps --json`. Both read real engine state. The suite stores timings without container contents. Image pulls, builds and container launch are outside this comparison.

### Reading the table

Each round launches fresh processes after one discarded warmup round. The Go runner times Run through output capture. Fixture preparation and assertions are outside the timer. P95 uses nearest rank (49th sorted sample of 51). Ops/s is 1,000 divided by mean wall milliseconds. It excludes fixture resets and does not model concurrency.

CPU time sums reported user and system time, including waited-for children. CPU percentage divides total CPU time by total wall time, so 100% represents one busy logical CPU. A separate GNU time pass measures the median of per-command peak RSS values. Linux can report the largest child for multi-process commands. This does not sum simultaneous resident memory. The initial direct fork readings reflected the runner's own memory footprint and were discarded.

### WSL sensitivity

An exploratory [31-round run](linux.json) with the inherited Windows-extended PATH measured 1,246.21 ms for direct Podman and 1,355.54 ms through Nova. The median paired difference was -15.18 ms. Some local tests ran concurrently. Tool lookup, cache state and load can affect both commands. These runs establish sensitivity to the environment, without isolating a single cause.

## In-process Go benchmarks

Medians of three Go benchmark runs. Times are microseconds per operation. The final columns use the Linux-only PATH. These calls skip process startup and package installation.

| Operation | Linux-only PATH | WSL inherited PATH | Windows | Bytes/op on Linux-only PATH | Allocs/op |
|---|---:|---:|---:|---:|---:|
| Go detection | 24.35 | 27.49 | 285.13 | 4,056 | 43 |
| Go plan | 36.58 | 49.54 | 593.23 | 4,984 | 57 |
| Node detection | 41.99 | 46.05 | 426.63 | 6,088 | 70 |
| Node plan | 77.67 | 69,083.44 | 13,071.58 | 9,248 | 115 |

The Node plan checks executable availability. The inherited WSL PATH found npm through Windows. The Linux-only PATH had Node but no npm, so the plan recorded a missing tool. Neither microbenchmark installs dependencies. This is a comparison of distinct lookup conditions. Raw runs are in [Linux](micro-linux-path.txt), [inherited WSL](micro-linux.txt) and [Windows](micro-windows.txt).

## Building linux/amd64

| Host and toolchain | Empty Go build cache | Warm median, 5 rebuilds | Executable bytes |
|---|---:|---:|---:|
| [Ubuntu WSL, Go 1.23.4](build-linux.json) | 60.3758 s | 1.6630 s | 8,120,228 |
| [Windows, Go 1.26.0](build-windows.json) | 90.9760 s | 2.5618 s | 8,424,269 |

Each build uses CGO_ENABLED=0 and cached modules. Only the Go build cache starts empty. The Linux source copy excluded .git. The Windows build used the checkout. Toolchains, filesystem and VCS stamping differ. Avoid attributing the difference solely to the OS.

## Repeat from the Nova repository root

Use Go 1.23.4 or newer, Git, Python 3.9+, GNU time, procps and coreutils. Populate the Go module cache first. The optional `-podman` cases also require a working Podman installation and ss. Omit that flag from both commands for a portable Linux subset.

```sh
go test ./...
go vet ./...
go test ./cmd -run '^$' -bench '^BenchmarkProject$' -benchmem -count=3
python3 benchmarks/build.py
out=$(mktemp -d)
CGO_ENABLED=0 go build -o "$out/nova" .
go run ./benchmarks -nova "$out/nova" -n 51 -podman > "$out/time.json"
go run ./benchmarks -nova "$out/nova" -n 11 -podman -memory > "$out/rss.json"
python3 benchmarks/report.py "$out/time.json" "$out/rss.json"
```

The [time samples](linux-path.json) and [memory samples](memory.json) reproduce the table with `python3 benchmarks/report.py benchmarks/linux-path.json benchmarks/memory.json`. CI runs a one-round smoke test without Podman or timing thresholds. Use a quiet machine and identical fixtures for performance comparisons.
