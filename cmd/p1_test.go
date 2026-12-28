package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func cliRun(t *testing.T, dir string, success bool, args ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := exec.Command(exe, append([]string{"-test.run=^TestAutomationHelper$", "--"}, args...)...)
	p.Dir = dir
	p.Env = append(os.Environ(), "NOVA_AUTOMATION_HELPER=1", "PATH="+dir)
	var stderr bytes.Buffer
	p.Stderr = &stderr
	data, err := p.Output()
	if (err == nil) != success {
		t.Fatalf("%v: %v, %s %s", args, err, data, stderr.String())
	}
	return string(data)
}

func TestAutomationHelper(t *testing.T) {
	if os.Getenv("NOVA_AUTOMATION_HELPER") != "1" {
		return
	}
	rootCmd.SetArgs(os.Args[3:])
	Execute()
	os.Exit(0)
}

func fixture(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptDev(t *testing.T) {
	d := t.TempDir()
	fixture(t, d, "package.json", `{"engines":{"node":">=22"},"scripts":{"dev":"vite","test":"vitest"},"devDependencies":{"vite":"5","typescript":"5"}}`)
	fixture(t, d, "pnpm-lock.yaml", "")
	out := cliRun(t, d, true, "project", "adopt", "--dry-run", "--json")
	var p projectInfo
	if json.Unmarshal([]byte(out), &p) != nil || p.RuntimeRequirement != ">=22" || p.TestRunner != "vitest" || p.Framework != "vite" || p.Language != "typescript" || p.PackageManager != "pnpm" || fileExists(filepath.Join(d, ".nova.yaml")) {
		t.Fatal(out)
	}
	cliRun(t, d, true, "project", "adopt", "--non-interactive", "--yes")
	cliRun(t, d, false, "project", "adopt", "--yes")
	if out := cliRun(t, d, true, "dev", "--dry-run"); !strings.Contains(out, `"pnpm" "run" "dev"`) {
		t.Fatal(out)
	}
	fixture(t, d, ".nova.yaml", "language: node\ndev:\n  command: npm start\n  services: [db]\n  port: 8080\n")
	out = cliRun(t, d, true, "dev", "--dry-run")
	if !strings.Contains(out, "podman-compose") || !strings.Contains(out, `"npm" "start"`) {
		t.Fatal(out)
	}
}

func TestNonInteractiveGenerators(t *testing.T) {
	d := t.TempDir()
	cliRun(t, d, false, "container", "dockerfile", "--non-interactive", "--language", "node", "--port", "90000")
	cliRun(t, d, true, "container", "dockerfile", "--non-interactive", "--language", "node", "--version", "22", "--port", "3100")
	data, _ := os.ReadFile(filepath.Join(d, "Dockerfile"))
	if !strings.Contains(string(data), "FROM node:22") || !strings.Contains(string(data), "EXPOSE 3100") {
		t.Fatal(string(data))
	}
	cliRun(t, d, true, "cluster", "manifest", "--non-interactive", "--image", "example:v1", "--app-name", "demo")
	cliRun(t, d, true, "container", "compose", "--non-interactive", "--count", "2", "--name", "api", "--name", "db", "--image", "node:22", "--image", "postgres:16")
	data, _ = os.ReadFile(filepath.Join(d, "docker-compose.yml"))
	if !strings.Contains(string(data), "postgres:16") || !strings.Contains(string(data), "node:22") {
		t.Fatal(string(data))
	}
	cliRun(t, d, true, "cluster", "daemonset", "--non-interactive")
	cliRun(t, d, true, "cluster", "netpol", "--non-interactive")
	cliRun(t, d, false, "container", "run", "--non-interactive")
}

func TestDoctorJSON(t *testing.T) {
	d := t.TempDir()
	fixture(t, d, ".nova.yaml", "language: go\nversion: '1.22'\n")
	for _, args := range [][]string{{"doctor", "go", "--json"}, {"project", "doctor", "--json"}} {
		out := cliRun(t, d, false, args...)
		var report healthReport
		if json.Unmarshal([]byte(out), &report) != nil || report.Status != "failed" || len(report.Checks) == 0 {
			t.Fatal(out)
		}
	}
}

func TestPortOwnership(t *testing.T) {
	rows := parseSockets("tcp LISTEN 0 4096 [::]:3000 [::]:* users:((\"node\",pid=12345678,fd=3))\nudp UNCONN 0 0 0.0.0.0:53 0.0.0.0:*")
	if len(rows) != 2 || rows[0].Port != 3000 || rows[0].PID != 12345678 {
		t.Fatal(rows)
	}
	if _, err := uniqueOwner(rows); err == nil {
		t.Fatal("accepted ambiguous owner")
	}
	m, err := parseMappings([]byte(`[{"Id":"abc","Names":["db"],"Ports":[{"host_port":5432,"protocol":"tcp","range":2}]}]`))
	if err != nil || len(m) != 2 || m[1].Port != 5433 {
		t.Fatal(m, err)
	}
	if _, err := uniqueOwner(m); err != nil {
		t.Fatal(err)
	}
	if _, err := uniqueOwner(append(rows[:1], m...)); err == nil {
		t.Fatal("accepted mixed owners")
	}
	n := 0
	if got := BuildPodmanLogsArgs(ContainerLogsConfig{ContainerID: "demo", Tail: &n}); !reflect.DeepEqual(got, []string{"logs", "--tail=0", "demo"}) {
		t.Fatal(got)
	}
}

func TestGeneratorFlags(t *testing.T) {
	t.Setenv("NOVA_FIXTURE", "sample")
	for _, line := range []string{
		"project makefile",
		"project ci",
		"container dockerignore",
		"cluster helm",
		"cluster kustomize",
		"cluster scaffold",
		"cluster ingress",
		"cluster configmap --count 1 --key NAME --value example",
		"cluster secret --count 1 --key NAME --value-env NOVA_FIXTURE",
		"cluster hpa",
		"cluster cronjob",
		"cluster pvc",
		"cluster statefulset",
		"cluster job",
		"cluster namespace",
		"cluster rbac",
	} {
		t.Run(line, func(t *testing.T) { cliRun(t, t.TempDir(), true, append(strings.Fields(line), "--non-interactive")...) })
	}
}

func TestDevDetection(t *testing.T) {
	for _, tc := range []struct{ file, data, command string }{
		{"go.mod", "module example.com/demo", "go run ."},
		{"main.py", "app = FastAPI()", "python3 -m uvicorn main:app --reload"},
		{"Cargo.toml", "", "cargo run"},
		{"manage.py", "", "python3 manage.py runserver"},
		{"compose.yaml", "", "podman-compose up"},
	} {
		d := t.TempDir()
		fixture(t, d, tc.file, tc.data)
		p, err := detectProject(d)
		if err != nil || strings.Join(p.Dev.Command, " ") != tc.command {
			t.Fatal(p, err)
		}
	}
}

func TestDevRunsInProject(t *testing.T) {
	d := t.TempDir()
	// Invoke this test executable, using an explicit argument list.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	argv, _ := json.Marshal([]string{exe, "-test.run=^TestDevChild$"})
	fixture(t, d, ".nova.yaml", "dev:\n  command: "+string(argv)+"\n  port: 8099\n")
	if !strings.Contains(cliRun(t, d, true, "dev"), "DEV_OK") {
		t.Fatal("child did not run")
	}
}

func TestDevChild(t *testing.T) {
	if os.Getenv("NOVA_AUTOMATION_HELPER") != "1" {
		return
	}
	if os.Getenv("PORT") != "8099" || !fileExists(".nova.yaml") {
		t.Fatal("wrong environment")
	}
	os.Stdout.WriteString("DEV_OK")
}

func TestOnboardPlan(t *testing.T) {
	d := t.TempDir()
	fixture(t, d, "package.json", "{}")
	fixture(t, d, "package-lock.json", "{}")
	fixture(t, d, ".env.example", "NOVA_MISSING_42=\nREADY=\n")
	fixture(t, d, ".env", "READY=not-for-output\n")
	out := cliRun(t, d, true, "project", "onboard", "--dry-run", "--json")
	var p onboarding
	if err := json.Unmarshal([]byte(out), &p); err != nil || !p.NewMetadata || len(p.Commands) != 1 || p.Commands[0][1] != "ci" || len(p.MissingEnv) != 1 || strings.Contains(out, "not-for-output") {
		t.Fatal(out, err)
	}
	if fileExists(filepath.Join(d, ".nova.yaml")) {
		t.Fatal("dry run wrote metadata")
	}
	cliRun(t, d, false, "project", "onboard", "--yes")
	if fileExists(filepath.Join(d, ".nova.yaml")) {
		t.Fatal("missing prerequisites wrote metadata")
	}
}
