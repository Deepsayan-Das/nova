package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type devConfig struct {
	Command  []string `yaml:"command,omitempty" json:"command,omitempty"`
	Port     int      `yaml:"port,omitempty" json:"port,omitempty"`
	Services []string `yaml:"services,omitempty" json:"services,omitempty"`
}

// Use argv, never a shell. A scalar is for simple whitespace-separated commands.
func (d *devConfig) UnmarshalYAML(n *yaml.Node) error {
	var fields struct {
		Command  yaml.Node
		Port     int
		Services []string
	}
	if err := n.Decode(&fields); err != nil {
		return err
	}
	d.Port, d.Services = fields.Port, fields.Services
	if fields.Command.Kind == yaml.ScalarNode {
		d.Command = strings.Fields(fields.Command.Value)
		return nil
	}
	if fields.Command.Kind != 0 {
		return fields.Command.Decode(&d.Command)
	}
	return nil
}

type projectInfo struct {
	NovaMetadata       `yaml:",inline"`
	RuntimeRequirement string    `yaml:"runtime_requirement,omitempty" json:"runtime_requirement,omitempty"`
	TestRunner         string    `yaml:"test_runner,omitempty" json:"test_runner,omitempty"`
	Containerfile      string    `yaml:"containerfile,omitempty" json:"containerfile,omitempty"`
	ComposeFile        string    `yaml:"compose_file,omitempty" json:"compose_file,omitempty"`
	Framework          string    `yaml:"framework,omitempty" json:"framework,omitempty"`
	PackageManager     string    `yaml:"package_manager,omitempty" json:"package_manager,omitempty"`
	Dev                devConfig `yaml:"dev,omitempty" json:"dev,omitempty"`
}

func detectProject(dir string) (projectInfo, error) {
	var p projectInfo
	has := func(name string) bool { return fileExists(filepath.Join(dir, name)) }
	for _, name := range []string{"Containerfile", "Dockerfile"} {
		if has(name) {
			p.Containerfile = name
			break
		}
	}
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		if has(name) {
			p.ComposeFile = name
			break
		}
	}
	switch {
	case has("package.json"):
		var pkg struct {
			Scripts, Dependencies, DevDependencies map[string]string
			Engines                                struct{ Node string }
			PackageManager                         string
		}
		data, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return p, err
		}
		if err = json.Unmarshal(data, &pkg); err != nil {
			return p, fmt.Errorf("package.json: %w", err)
		}
		p.Language = "node"
		p.RuntimeRequirement = pkg.Engines.Node
		if script := pkg.Scripts["test"]; script != "" {
			p.TestRunner = "test script"
			for _, runner := range []string{"vitest", "jest", "mocha", "node --test"} {
				if strings.Contains(script, runner) {
					p.TestRunner = runner
					break
				}
			}
		}
		if has("tsconfig.json") || pkg.DevDependencies["typescript"] != "" {
			p.Language = "typescript"
		}
		for _, f := range []string{"next", "vite", "express", "react"} {
			if pkg.Dependencies[f] != "" || pkg.DevDependencies[f] != "" {
				p.Framework = f
				break
			}
		}
		p.PackageManager = "npm"
		for _, pair := range [][2]string{{"pnpm", "pnpm-lock.yaml"}, {"yarn", "yarn.lock"}, {"bun", "bun.lock"}, {"bun", "bun.lockb"}} {
			if has(pair[1]) {
				p.PackageManager = pair[0]
				break
			}
		}
		switch manager, _, _ := strings.Cut(pkg.PackageManager, "@"); manager {
		case "npm", "pnpm", "yarn", "bun":
			p.PackageManager = manager
		}
		for _, script := range []string{"dev", "start"} {
			if pkg.Scripts[script] != "" {
				p.Dev.Command = []string{p.PackageManager, "run", script}
				break
			}
		}
	case has("go.mod"):
		p.Language = "go"
		p.TestRunner = "go test"
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if parts := strings.Fields(line); len(parts) == 2 && parts[0] == "go" {
					p.RuntimeRequirement = parts[1]
					break
				}
			}
		}
		p.Dev.Command = []string{"go", "run", "."}
	case has("Cargo.toml"):
		p.Language = "rust"
		p.TestRunner = "cargo test"
		p.Dev.Command = []string{"cargo", "run"}
	case has("manage.py"), has("pyproject.toml"), has("requirements.txt"), has("main.py"), has("run.py"), has("app.py"):
		p.Language = "python"
		if has("pytest.ini") || has("conftest.py") {
			p.TestRunner = "pytest"
		}
		switch {
		case has("manage.py"):
			p.Framework = "django"
			p.Dev.Command = []string{"python3", "manage.py", "runserver"}
		case has("run.py"):
			p.Dev.Command = []string{"python3", "run.py"}
		default:
			for _, file := range []string{"main.py", "app.py"} {
				if !has(file) {
					continue
				}
				content, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil {
					return p, err
				}
				if strings.Contains(string(content), "FastAPI(") {
					p.Framework = "fastapi"
					p.Dev.Command = []string{"python3", "-m", "uvicorn", strings.TrimSuffix(file, ".py") + ":app", "--reload"}
				} else {
					p.Dev.Command = []string{"python3", file}
				}
				break
			}
		}
	case has("pom.xml"), has("build.gradle"), has("build.gradle.kts"):
		p.Language = "java"
	case has("CMakeLists.txt"):
		p.Language = "cpp"
	case p.ComposeFile != "":
		p.Language = "compose"
		p.Dev.Command = []string{"podman-compose", "up"}
	default:
		return p, fmt.Errorf("no supported project manifest in %s", dir)
	}
	if len(p.Dev.Command) == 0 && p.ComposeFile != "" {
		p.Dev.Command = []string{"podman-compose", "up"}
	}
	p.Template = "adopted"
	p.CreatedAt = time.Now().Format("2006-01-02")
	p.NovaVersion = Version
	return p, nil
}

func projectDir(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "."
}

func adoptProject(cmd *cobra.Command, args []string) error {
	dir := projectDir(args)
	p, err := detectProject(dir)
	if err != nil {
		return err
	}
	data, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ".nova.yaml")
	dry, _ := cmd.Flags().GetBool("dry-run")
	yes, _ := cmd.Flags().GetBool("yes")
	if dry {
		if jsonMode(cmd) {
			return outputJSON(cmd, p)
		}
		fmt.Fprint(cmd.OutOrStdout(), string(data))
		return nil
	}
	if !yes {
		if nonInteractive || jsonMode(cmd) {
			return fmt.Errorf("use --yes to create %s or --dry-run to preview", path)
		}
		fmt.Fprint(cmd.OutOrStdout(), string(data))
		if err := confirmAction(cmd, "Create "+path+"?"); err != nil {
			return err
		}
	}
	if err = writeMetadata(dir, p); err != nil {
		return err
	}
	if jsonMode(cmd) {
		return outputJSON(cmd, p)
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Created", path)
	return nil
}

func runDev(cmd *cobra.Command, args []string) error {
	dir := projectDir(args)
	var p projectInfo
	data, err := os.ReadFile(filepath.Join(dir, ".nova.yaml"))
	if err == nil {
		if err = yaml.Unmarshal(data, &p); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if len(p.Dev.Command) == 0 {
		detected, err := detectProject(dir)
		if err != nil {
			return err
		}
		p.Dev.Command = detected.Dev.Command
	}
	if len(p.Dev.Command) == 0 || strings.TrimSpace(p.Dev.Command[0]) == "" {
		return fmt.Errorf("set dev.command in .nova.yaml for this project")
	}
	if p.Dev.Port < 0 || p.Dev.Port > 65535 {
		return fmt.Errorf("invalid dev.port")
	}
	dry, _ := cmd.Flags().GetBool("dry-run")
	run := func(argv []string, port int) error {
		if dry {
			fmt.Fprintf(cmd.OutOrStdout(), "%q\n", argv)
			return nil
		}
		child := exec.Command(argv[0], argv[1:]...)
		child.Dir = dir
		child.Stdin = cmd.InOrStdin()
		child.Stdout = cmd.OutOrStdout()
		child.Stderr = cmd.ErrOrStderr()
		if port != 0 {
			child.Env = append(child.Environ(), fmt.Sprintf("PORT=%d", port))
		}
		if err := child.Run(); err != nil {
			return fmt.Errorf("%s: %w", argv[0], err)
		}
		return nil
	}
	if len(p.Dev.Services) > 0 {
		// Check the foreground command before starting background dependencies.
		if !dry && !strings.ContainsAny(p.Dev.Command[0], "/\\") {
			if _, err := exec.LookPath(p.Dev.Command[0]); err != nil {
				return err
			}
		}
		for _, svc := range p.Dev.Services {
			if svc == "" || strings.HasPrefix(svc, "-") {
				return fmt.Errorf("invalid service name")
			}
		}
		if err := run(append([]string{"podman-compose", "up", "-d"}, p.Dev.Services...), 0); err != nil {
			return err
		}
	}
	return run(p.Dev.Command, p.Dev.Port)
}

func init() {
	adopt := &cobra.Command{Use: "adopt [path]", Short: "Detect an existing project and create .nova.yaml", Args: cobra.MaximumNArgs(1), RunE: adoptProject}
	adopt.Flags().BoolP("yes", "y", false, "Create new metadata without confirmation")
	adopt.Flags().Bool("dry-run", false, "Preview metadata without writing")
	addJSON(adopt)
	projectCmd.AddCommand(adopt)
	dev := &cobra.Command{Use: "dev [path]", Short: "Start a project's development command", Args: cobra.MaximumNArgs(1), RunE: runDev}
	dev.Flags().Bool("dry-run", false, "Preview commands without executing")
	rootCmd.AddCommand(dev)
}

func writeMetadata(dir string, p projectInfo) error {
	path := filepath.Join(dir, ".nova.yaml")
	data, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return nil
}
