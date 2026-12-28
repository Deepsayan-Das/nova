package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func projectGit(dir string, args ...string) *exec.Cmd {
	c := exec.Command("git", args...)
	c.Dir = dir
	return c
}

func gitProjectRoot(dir string) error {
	// A redirected index could classify a tracked file as disposable.
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
		if _, set := os.LookupEnv(key); set {
			return fmt.Errorf("unset %s before selecting a project", key)
		}
	}
	prefix, err := projectGit(dir, "rev-parse", "--show-prefix").Output()
	if err != nil || (string(prefix) != "\n" && string(prefix) != "\r\n") {
		return fmt.Errorf("select the root of a Git working tree")
	}
	return nil
}

func snapshotProject(cmd *cobra.Command, args []string) error {
	dir := projectDir(args)
	if err := gitProjectRoot(dir); err != nil {
		return err
	}
	rev, err := projectGit(dir, "rev-parse", "--verify", "HEAD^{commit}").Output()
	if err != nil {
		return fmt.Errorf("snapshot requires a committed HEAD")
	}
	commit := strings.TrimSpace(string(rev))
	name, _ := cmd.Flags().GetString("output")
	if name == "" {
		name = "nova-" + commit[:12] + ".zip"
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	archive := projectGit(dir, "archive", "--format=zip", commit)
	archive.Stdout = f
	err = archive.Run()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(name)
		return fmt.Errorf("git archive: %w", err)
	}
	if jsonMode(cmd) {
		return outputJSON(cmd, map[string]string{"commit": commit, "archive": name, "scope": "committed tree only"})
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Archived commit %s to %q (excludes working changes)\n", commit, name)
	return nil
}

func cacheFile(dir, rel string) (os.FileInfo, error) {
	if !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("invalid cache path")
	}
	path := dir
	var info os.FileInfo
	for _, part := range strings.Split(rel, "/") {
		path = filepath.Join(path, part)
		var err error
		info, err = os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing cache link %q", rel)
		}
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("unexpected cache entry %q", rel)
	}
	return info, nil
}

func cleanProject(cmd *cobra.Command, args []string) error {
	dir := projectDir(args)
	if err := gitProjectRoot(dir); err != nil {
		return err
	}
	yes, _ := cmd.Flags().GetBool("yes")
	dry, _ := cmd.Flags().GetBool("dry-run")
	apply := yes && !dry
	raw, err := projectGit(dir, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--", ".pytest_cache/", ".mypy_cache/", ".ruff_cache/", "__pycache__/").Output()
	if err != nil {
		return fmt.Errorf("listing ignored cache files: %w", err)
	}
	paths := []string{}
	var total int64
	for _, b := range bytes.Split(raw, []byte{0}) {
		if len(b) == 0 {
			continue
		}
		rel := string(b)
		if !strings.HasPrefix(rel, ".pytest_cache/") && !strings.HasPrefix(rel, ".mypy_cache/") && !strings.HasPrefix(rel, ".ruff_cache/") && !strings.HasPrefix(rel, "__pycache__/") {
			return fmt.Errorf("unexpected path %q", rel)
		}
		info, err := cacheFile(dir, rel)
		if err != nil {
			return err
		}
		paths = append(paths, rel)
		total += info.Size()
	}
	if apply {
		for _, rel := range paths {
			if _, err := cacheFile(dir, rel); err != nil {
				return err
			}
			if err := os.Remove(filepath.Join(dir, rel)); err != nil {
				return err
			}
		}
	}
	if jsonMode(cmd) {
		return outputJSON(cmd, map[string]any{"applied": apply, "files": paths, "bytes": total})
	}
	for _, p := range paths {
		fmt.Fprintf(cmd.OutOrStdout(), "%q\n", p)
	}
	action := "Preview (use --yes to delete)"
	if apply {
		action = "Deleted"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s: %d ignored cache files, %d bytes\n", action, len(paths), total)
	return nil
}

func init() {
	snapshot := &cobra.Command{Use: "snapshot [path]", Short: "Archive committed HEAD only, including any tracked secrets", Args: cobra.MaximumNArgs(1), RunE: snapshotProject}
	snapshot.Flags().StringP("output", "o", "", "New ZIP path relative to the current directory")
	clean := &cobra.Command{Use: "clean [path]", Aliases: []string{"cleanup"}, Short: "Preview ignored files in top-level Python caches", Args: cobra.MaximumNArgs(1), RunE: cleanProject}
	clean.Flags().BoolP("yes", "y", false, "Delete listed cache files")
	clean.Flags().Bool("dry-run", false, "Always preview, even with --yes")
	addJSON(snapshot)
	addJSON(clean)
	projectCmd.AddCommand(snapshot, clean)
}
