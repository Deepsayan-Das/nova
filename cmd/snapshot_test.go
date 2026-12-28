package cmd

import (
	"archive/zip"
	"bytes"
	"github.com/spf13/cobra"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectSnapshotAndClean(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	git := func(args ...string) {
		t.Helper()
		if out, err := projectGit(dir, args...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(path(name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("src", "committed")
	if err := os.Mkdir(path(".pytest_cache"), 0700); err != nil {
		t.Fatal(err)
	}
	write(".pytest_cache/tracked", "keep")
	git("add", "src", ".pytest_cache/tracked")
	git("-c", "user.name=Fixture", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "base")
	write("src", "modified")
	write(".gitignore", ".pytest_cache/\n.env\n")
	write(".env", "secret")
	write(".pytest_cache/junk", "abc")
	run := func(want bool, args ...string) string {
		t.Helper()
		c, _, err := projectCmd.Find(args)
		if err != nil || c == projectCmd {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		copyCmd := &cobra.Command{}
		addJSON(copyCmd)
		copyCmd.Flags().String("output", path("snap.zip"), "")
		copyCmd.Flags().Bool("yes", false, "")
		copyCmd.Flags().Bool("dry-run", false, "")
		copyCmd.SetOut(&buf)
		if err := copyCmd.ParseFlags(args[1:]); err != nil {
			t.Fatal(err)
		}
		if err := c.RunE(copyCmd, []string{dir}); (err == nil) != want {
			t.Fatalf("%v: %v", args, err)
		}
		return buf.String()
	}
	run(true, "snapshot")
	run(false, "snapshot")
	z, err := zip.OpenReader(path("snap.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	f, err := z.Open("src")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || string(data) != "committed" {
		t.Fatal("wrong snapshot")
	}
	if _, err := z.Open(".env"); err == nil {
		t.Fatal("included untracked file")
	}
	for _, flags := range [][]string{{"clean", "--json"}, {"cleanup", "--yes", "--dry-run"}} {
		if !strings.Contains(run(true, flags...), "junk") {
			t.Fatal("missing preview")
		}
		if _, err := os.Stat(path(".pytest_cache/junk")); err != nil {
			t.Fatal(err)
		}
	}
	run(true, "clean", "--yes")
	if _, err := os.Stat(path(".pytest_cache/junk")); !os.IsNotExist(err) {
		t.Fatal("cache still present")
	}
	for _, name := range []string{"src", ".env", ".pytest_cache/tracked"} {
		if _, err := os.Stat(path(name)); err != nil {
			t.Fatal(err)
		}
	}
	if gitProjectRoot(path(".pytest_cache")) == nil {
		t.Fatal("accepted subdir")
	}
	if os.Symlink(path("src"), path(".pytest_cache/link")) == nil {
		run(false, "clean", "--yes")
	}
	t.Setenv("GIT_INDEX_FILE", path("empty-index"))
	run(false, "clean", "--yes")
}
