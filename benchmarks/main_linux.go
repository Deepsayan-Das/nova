//go:build linux

// Time new processes against private fixtures. No shell or network is needed.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type sample struct {
	WallMS   float64
	UserMS   float64
	SystemMS float64
	PeakKiB  int64 `json:"-"`
}
type result struct {
	MedianMS, P95MS, MeanMS, MeanCPUMS, CorePercent, OpsPerSec float64
	Samples                                                    []sample
}

func summarize(s []sample) result {
	var r result
	r.Samples = s
	var times []float64
	for _, v := range s {
		times = append(times, v.WallMS)
		r.MeanMS += v.WallMS
		r.MeanCPUMS += v.UserMS + v.SystemMS
	}
	sort.Float64s(times)
	n := len(s)
	r.MeanMS /= float64(n)
	r.MeanCPUMS /= float64(n)
	r.CorePercent = 100 * r.MeanCPUMS / r.MeanMS
	r.MedianMS = (times[(n-1)/2] + times[n/2]) / 2
	r.P95MS = times[int(math.Ceil(.95*float64(n)))-1]
	r.OpsPerSec = 1000 / r.MeanMS
	return r
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func check(ok bool) {
	if !ok {
		panic("fixture verification failed")
	}
}

var memory = flag.Bool("memory", false, "separate peak RSS pass via GNU time, no timing statistics")

func run(dir string, args ...string) (sample, []byte) {
	// A fork can inherit the Go runner's high-water mark. Use a small
	// intermediate process only in the dedicated memory pass.
	if *memory {
		args = append([]string{"/usr/bin/time", "-f", "%M", "-o", filepath.Join(filepath.Dir(dir), ".peak")}, args...)
	}
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	var out, errout bytes.Buffer
	c.Stdout = &out
	c.Stderr = &errout
	start := time.Now()
	err := c.Run()
	elapsed := time.Since(start)
	if err != nil {
		panic(fmt.Sprintf("%s: %v %s", args, err, errout.String()))
	}
	p := c.ProcessState
	if *memory {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(dir), ".peak"))
		must(err)
		k, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		must(err)
		return sample{PeakKiB: k}, out.Bytes()
	}
	return sample{WallMS: float64(elapsed) / 1e6, UserMS: float64(p.UserTime()) / 1e6, SystemMS: float64(p.SystemTime()) / 1e6}, out.Bytes()
}
func main() {
	bin := flag.String("nova", "./nova", "Nova executable")
	n := flag.Int("n", 31, "measured rounds after one warmup")
	podman := flag.Bool("podman", false, "also time real read-only Podman listings")
	flag.Parse()
	check(*n > 0)
	src, err := os.ReadFile(*bin)
	must(err)
	tmp, err := os.MkdirTemp("", "nova-bench-")
	must(err)
	defer os.RemoveAll(tmp)
	nova := filepath.Join(tmp, "nova")
	must(os.WriteFile(nova, src, 0700))
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "GIT_") {
			must(os.Unsetenv(strings.SplitN(v, "=", 2)[0]))
		}
	}
	must(os.Setenv("GIT_CONFIG_NOSYSTEM", "1"))
	must(os.Setenv("GIT_CONFIG_GLOBAL", "/dev/null"))
	must(os.Setenv("GOPROXY", "off"))
	must(os.Setenv("GOWORK", "off"))
	must(os.Setenv("GOTOOLCHAIN", "local"))
	repo := filepath.Join(tmp, "repo")
	cache := filepath.Join(repo, ".pytest_cache")
	must(os.MkdirAll(cache, 0700))
	write := func(path, s string) { must(os.WriteFile(path, []byte(s), 0600)) }
	write(filepath.Join(repo, ".gitignore"), ".pytest_cache/\n")
	for j := 0; j < 100; j++ {
		write(filepath.Join(repo, strconv.Itoa(j)+".txt"), strings.Repeat("Nova fixture 01\n", 640))
	}
	run(repo, "git", "init", "-q")
	run(repo, "git", "add", ".")
	run(repo, "git", "-c", "user.name=Benchmark", "-c", "user.email=bench@example.invalid", "commit", "-qm", "fixture")
	raw := map[string][]sample{}
	for i := -1; i < *n; i++ {
		round := filepath.Join(tmp, strconv.Itoa(i))
		must(os.Mkdir(round, 0700))
		measure := func(name, dir string, args ...string) []byte {
			s, b := run(dir, args...)
			if i >= 0 {
				raw[name] = append(raw[name], s)
			}
			return b
		}
		check(len(measure("version", round, nova, "--version")) > 0)
		measure("help", round, nova, "--help")
		check(json.Valid(measure("resources", round, nova, "system", "resources", "--json")))
		measure("scaffold", round, nova, "project", "init", "demo", "--lang", "go", "--template", "cli", "--git=false", "--non-interactive")
		_, err := os.Stat(filepath.Join(round, "demo", "main.go"))
		must(err)
		write(filepath.Join(round, "go.mod"), "module example.org/fixture\n\ngo 1.20\n")
		for _, name := range []string{"detect", "plan", "onboard"} {
			args := []string{nova, "project", "onboard", "--json", "--non-interactive"}
			if name == "detect" {
				args[2] = "adopt"
			}
			if name == "onboard" {
				args = append(args, "--yes")
			} else {
				args = append(args, "--dry-run")
			}
			b := measure(name, round, args...)
			var m map[string]any
			must(json.Unmarshal(b, &m))
			switch name {
			case "detect":
				check(m["language"] == "go")
			case "plan":
				check(m["create_metadata"] == true)
			case "onboard":
				check(m["applied"] == true)
			}
		}
		_, err = os.Stat(filepath.Join(round, ".nova.yaml"))
		must(err)
		measure("dev_preview", round, nova, "dev", "--dry-run")
		measure("go_download", round, "go", "mod", "download")
		measure("git_archive", repo, "git", "archive", "--format=zip", "-o", filepath.Join(round, "direct.zip"), "HEAD")
		archive := filepath.Join(round, "snapshot.zip")
		measure("snapshot", repo, nova, "project", "snapshot", "-o", archive, "--json")
		z, err := zip.OpenReader(archive)
		must(err)
		check(len(z.File) == 101)
		must(z.Close())
		for j := 0; j < 100; j++ {
			write(filepath.Join(cache, strconv.Itoa(j)), strings.Repeat("a", 1024))
		}
		for _, name := range []string{"preview", "clean"} {
			args := []string{nova, "project", "clean", "--json"}
			if name == "clean" {
				args = append(args, "--yes")
			}
			var m struct {
				Bytes   int
				Applied bool
			}
			must(json.Unmarshal(measure(name, repo, args...), &m))
			check(m.Bytes == 102400 && m.Applied == (name == "clean"))
		}
		left, err := os.ReadDir(cache)
		must(err)
		check(len(left) == 0)
		if *podman {
			check(json.Valid(measure("ports", round, nova, "ports", "--json")))
			order := []string{"direct", "wrapped"}
			if i%2 == 0 {
				order[0], order[1] = order[1], order[0]
			}
			for _, name := range order {
				args := []string{"podman", "ps", "--format", "json"}
				if name == "wrapped" {
					args = []string{nova, "container", "ps", "--json"}
				}
				var rows []json.RawMessage
				must(json.Unmarshal(measure(name, round, args...), &rows))
			}
		}
	}
	if *memory {
		peaks := map[string][]int64{}
		for name, rows := range raw {
			for _, row := range rows {
				peaks[name] = append(peaks[name], row.PeakKiB)
			}
		}
		must(json.NewEncoder(os.Stdout).Encode(map[string]any{"peak_kib": peaks, "rounds": *n}))
		return
	}
	results := map[string]result{}
	for name, s := range raw {
		results[name] = summarize(s)
	}
	must(json.NewEncoder(os.Stdout).Encode(map[string]any{"results": results, "rounds": *n, "binary_bytes": len(src), "arch": runtime.GOARCH, "cpus": runtime.NumCPU(), "harness_go": runtime.Version()}))
}
