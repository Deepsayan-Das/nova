[![CI](https://github.com/Deepsayan-Das/nova/actions/workflows/ci.yml/badge.svg)](https://github.com/Deepsayan-Das/nova/actions/workflows/ci.yml)

# Nova — GalactOS Command-Line Interface

See the [benchmark suite and measured results](benchmarks/README.md) for CLI latency, throughput, CPU time, peak memory, Podman comparisons, Go allocations and build costs.

`nova` is the primary command-line tool for **GalactOS**, a custom Linux operating system distribution. Built in Go using the Cobra framework, `nova` provides developer utilities, container management powered by Podman, Kubernetes manifest generation, system diagnostics, project templating, and automated tool installation.

---

## Command status

Container operations and generators return a nonzero status on failure. For a batch removal, Nova attempts all targets and reports any failures together. Both `nova doctor` and `nova project doctor` return a nonzero status for failed checks. Project warnings alone still allow success.

## Key Features

- 🐳 **Container Execution & Management (Podman-native)**
  - Interactive multi-stage Dockerfile generator (`nova container dockerfile`).
  - Interactive `docker-compose.yml` generator (`nova container compose`).
  - Live container image builder with real-time log streaming (`nova container build`).
  - Container runner with foreground/detached support (`nova container run`).
  - Container lifecycle management (`nova container ps`, `nova container stop`, `nova container logs`).

- ☸️ **Kubernetes Cluster Manifests**
  - Interactive Kubernetes Deployment & Service generator writing clean YAML manifests to `./k8s/` (`nova cluster manifest`).

- 🩺 **Project Doctor & Environment Health**
  - Scans project requirements (Node.js, Python, Go, Rust, Java), verifies installed runtime versions against `.nova.yaml`, and recommends version fix commands (`nova project doctor`).

- 🛠️ **System Utilities & Package Installer**
  - Automated package installer (`nova install <tool>`).
  - System diagnostics and hardware benchmarking (`nova system`).
  - Project starter initialization (`nova init`).

---

## Installation & Setup

### Option 1: Install via APT Repository (Debian / Ubuntu / GalactOS)

Import the GPG key and add the official APT repository:

```bash
# 1. Import GPG Key
curl -fsSL https://deepsayan-das.github.io/nova/KEY.gpg | sudo gpg --dearmor -o /etc/apt/keyrings/galactos.gpg

# 2. Add APT Repository
echo "deb [signed-by=/etc/apt/keyrings/galactos.gpg] https://deepsayan-das.github.io/nova stable main" | sudo tee /etc/apt/sources.list.d/galactos.list

# 3. Update & Install
sudo apt update
sudo apt install nova
```

### Option 2: Build Debian Package (.deb) Locally

To build a `.deb` package locally using the automated build script:

```bash
chmod +x build_deb.sh
./build_deb.sh 1.0.0 1
sudo dpkg -i nova_1.0.0-1_amd64.deb
```

### Option 3: Building from Source

Clone the repository and compile using Go:

```bash
git clone https://github.com/Deepsayan-Das/nova.git
cd nova
go build -o nova main.go
```

To install globally on your system:

```bash
go install
```

---

## Command Reference

### 1. Container Commands (`nova container`)

`nova container` exposes subcommands for container lifecycle management and manifest generation:

#### `nova container dockerfile`
Interactively generates a single-stage or multi-stage `Dockerfile`.
```bash
nova container dockerfile
```
- **Options**: Select base image (`node`, `python`, `go`, `custom`), version tag, port, working directory, entry command, and multi-stage build flag.
- **Output**: Generates `./Dockerfile`.

#### `nova container compose`
Interactively configures services, ports, environment variables, and `depends_on` relationships.
```bash
nova container compose
```
- **Output**: Generates `./docker-compose.yml`.

#### `nova container build`
Builds a container image using Podman with live output streaming.
```bash
# Interactive tag prompt using default Dockerfile
nova container build

# Specify custom tag and Dockerfile
nova container build -t my-app:latest -f Dockerfile.prod .
```

#### `nova container run`
Runs a container from an image via Podman.
```bash
# Foreground execution with port mapping
nova container run node:20-alpine -p 3000:3000

# Detached background execution with custom name and environment variables
nova container run node:20-alpine -d --name web-api -e NODE_ENV=production -p 8080:8080
```

#### `nova container ps`
Lists running or all containers via Podman.
```bash
# List running containers
nova container ps

# List all containers (including stopped)
nova container ps -a
```

#### `nova container stop`
Stops a running container.
```bash
nova container stop web-api
```

#### `nova container logs`
Fetches logs from a container.
```bash
# Print recent logs
nova container logs web-api

# Stream/follow logs live
nova container logs web-api -f
```

---

### 2. Kubernetes Cluster Commands (`nova cluster`)

#### `nova cluster manifest`
Interactively generates production-ready Kubernetes Deployment and Service YAML manifests.
```bash
nova cluster manifest
```
- **Prompts**: Application name, container image, replica count, container port, and service type (`ClusterIP`, `NodePort`, `LoadBalancer`).
- **Output**: Generates `./k8s/deployment.yaml` and `./k8s/service.yaml`.

---

### 3. Development & Health Commands

#### `nova project doctor`
Inspects project runtime environments and compares active versions against `.nova.yaml` metadata.
```bash
nova project doctor
```

#### `nova install`
Installs system dependencies and toolchain packages.
```bash
# List available tools in registry
nova install

# Install a specific tool (e.g. podman, go, node)
nova install podman
```

#### `nova system`
Displays GalactOS system information, memory usage, CPU stats, and runs quick diagnostic checks.
```bash
nova system
```

#### `nova init`
Initializes a new GalactOS project workspace with `.nova.yaml` metadata.
```bash
nova init
```

#### `nova version`
Prints the current Nova CLI version.
```bash
nova version
```

---

## Architecture Principles

1. **Separation of Concerns**:
   - **Interactive Prompt Wizards**: Handled in command handlers (`Run: func(...)`) using `survey/v2`.
   - **Pure Generators**: Core logic functions (`GenerateDockerfile`, `GenerateCompose`, `GenerateK8sDeployment`, `BuildPodmanRunArgs`) accept configuration structs and return pure string/slice outputs.

2. **Podman-Native Runtime Integration**:
   - Podman is the primary container engine for GalactOS.
   - Real-time build/run logs stream directly to standard stdout/stderr streams.
   - Missing executable checks provide clear actionable installation steps (`nova install podman`).

3. **Comprehensive Testability**:
   - Generator functions and argument builders are 100% unit-testable without requiring a running Podman daemon or file IO side effects.

---

## Running Tests

Run the complete unit test suite:

```bash
go test -v ./...
```

Run static analysis:

```bash
go vet ./...
```

---

## License

Copyright © 2026 Deepsayan Das. Distributed under the project license terms.

## Existing projects and development servers

Run these in a trusted project directory, or pass a directory as the first argument after the command.

```sh
nova project adopt --dry-run --json
nova project adopt --yes
nova dev --dry-run
nova dev
```

Adoption inspects the selected directory, previews metadata and asks before creating `.nova.yaml`. It never replaces an existing file or installs dependencies. Use `--yes` to write in JSON or non-interactive mode. Detection includes Node and TypeScript, Go, Rust, Python, Java, CMake and Compose. Framework, runtime requirement, test runner, package manager and container files are recorded when recognized. Detection checks the project root, so select a specific package in a monorepo.

`nova dev` can run without adoption. It prefers a configured command, then looks for Node dev/start scripts, Go, Cargo, Django, FastAPI, Python scripts or a Compose file. Projects without a recognized entry point need a command. Use an argument list to preserve spaces. A simple string is split on whitespace, with no shell expansion.

```yaml
dev:
  command: [pnpm, run, dev]
  port: 3000
  services: [postgres, redis]
```

The optional services start via `podman-compose up -d` and stay running after the foreground process exits. The optional port sets `PORT` for the child. Review project scripts and metadata before running them. A dry run prints the commands without starting services.

## Port ownership on Linux

```sh
nova ports
nova ports 3000 --json
nova ports --free 3000
```

Nova combines TCP and UDP listeners from `ss` (iproute2) with published ports from the current user's Podman instance. Container forwarding can produce both host and Podman rows. The owner may be hidden by OS permissions. JSON lists port, protocol, address, name, source and available PID or container ID.

`--free` requires an interactive confirmation for one identifiable owner. Nova rechecks ownership, then requests SIGTERM for a host process or stops the entire container. This can affect other ports. Run `nova ports 3000` again to verify shutdown. No automatic escalation or forced kill is performed.

## Automation

| Invocation | JSON on stdout |
| --- | --- |
| `nova doctor go --json` | Overall status and checks with status and message |
| `nova project doctor --json` | The same report plus project metadata |
| `nova container ps -a --json` | Podman container array |
| `nova system resources --json` | Linux CPU count, memory and root disk measurements in bytes |
| `nova project adopt --dry-run --json` | Detected project metadata |
| `nova ports --json` | Linux listener and container mappings |

Completed health reports use `ok`, `warning` or `failed`. Failed checks still produce a report and exit nonzero. Setup failures such as missing metadata can return only a diagnostic on stderr. Resource reporting needs `nproc`, `free` and GNU `df`.

### Generating files without prompts

```sh
nova container dockerfile --language node --version 22 --port 3000 --non-interactive
nova container compose --name api --image node:22 --ports 3000:3000 --non-interactive
nova cluster manifest --app-name api --image example/api:v1 --non-interactive
nova project ci --provider "GitHub Actions" --language go --non-interactive
nova container logs --tail 50 web-api
```

Generators write to the current directory and can overwrite generated files. Use each command's `--help` for input flags. With `--non-interactive`, Nova uses defaults and fails if required input is missing. Without it, unanswered questions remain interactive. This controls Nova prompts only, not programs launched by Nova.

Repeat Compose flags in service order with `--count N`. For Kubernetes Secrets, pass `--key NAME --value-env ENV_NAME` per entry and specify `--count`. Values come from the environment. Generated Secret manifests still contain sensitive data. Cluster deletion requires explicit `--yes` in non-interactive mode. Container exec needs an explicit command after `--` in that mode.

## Onboarding a cloned project

```sh
nova project onboard --dry-run --json
nova project onboard
nova project onboard --services --yes --non-interactive
```

Preview first. Nova detects the project, checks tools, compares `.env.example` keys with the environment and `.env`, and plans any missing metadata. It preserves existing `.nova.yaml` files. Missing tools block application. Missing environment keys produce a warning without copying values.

In a trusted checkout, approve the plan to run npm ci/install, pnpm/yarn/bun install, Go module download, Cargo fetch or a Linux Python virtual environment with requirements.txt. Other layouts may receive checks only. The optional `--services` starts the Compose stack in the background. Installers can execute project code. An interrupted or failed installation may leave completed steps in place. JSON output goes to stdout and child command output to stderr.
## Project snapshots and cleanup

Run from a trusted Git working-tree root or supply its path. Both commands accept `--json`.

```sh
nova project snapshot -o ../baseline.zip
nova project clean --dry-run
nova project clean --yes
```

Snapshot uses Git archive on the resolved HEAD commit. It refuses overwrites and defaults to nova-<short-commit>.zip in the calling directory. Commit intended changes first. Git archive rules apply, including export-ignore. Tracked secrets can be included. The ZIP excludes local edits, untracked files, history and submodule contents.

Clean (alias `cleanup`) previews by default. Only ignored, untracked regular files inside the root .pytest_cache, .ruff_cache, .mypy_cache and __pycache__ directories qualify. It leaves empty directories in place. Stop writers first. Review paths before applying, since removal is permanent and a failure can leave a partial cleanup. Dry run wins over --yes. A snapshot cannot recover ignored caches.
