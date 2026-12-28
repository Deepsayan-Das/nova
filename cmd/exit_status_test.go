package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCLIStatus(t *testing.T) {
	if os.Getenv("NOVA_STATUS_HELPER") == "1" {
		rootCmd.SetArgs(os.Args[3:])
		Execute()
		return
	}
	for _, args := range []string{"container ps", "container logs demo", "container stop demo", "container images", "container inspect demo", "container rm a b", "container rmi a b", "container build", "doctor nonexistent-tool", "version"} {
		t.Run(args, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			proc := exec.Command(exe, append([]string{"-test.run=^TestCLIStatus$", "--"}, strings.Fields(args)...)...)
			proc.Dir = t.TempDir()
			proc.Env = append(os.Environ(), "NOVA_STATUS_HELPER=1", "PATH="+proc.Dir)
			var stderr bytes.Buffer
			proc.Stderr = &stderr
			err = proc.Run()
			if args == "version" {
				if err != nil {
					t.Fatal(err, stderr.String())
				}
				return
			}
			if err == nil || proc.ProcessState.ExitCode() != 1 || !strings.Contains(stderr.String(), "Error:") {
				t.Fatalf("expected status 1 with a diagnostic, got %v, stderr %q", err, stderr.String())
			}
		})
	}
}
