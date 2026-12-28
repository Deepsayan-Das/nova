package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type onboarding struct {
	Project      projectInfo `json:"project"`
	NewMetadata  bool        `json:"create_metadata"`
	Commands     [][]string  `json:"commands"`
	MissingTools []string    `json:"missing_tools"`
	MissingEnv   []string    `json:"missing_env"`
	Applied      bool        `json:"applied"`
}

func planOnboarding(dir string, services bool) (onboarding, error) {
	plan := onboarding{Commands: [][]string{}, MissingTools: []string{}, MissingEnv: []string{}}
	detected, err := detectProject(dir)
	if err != nil {
		return plan, err
	}
	plan.Project = detected
	path := filepath.Join(dir, ".nova.yaml")
	if data, err := os.ReadFile(path); os.IsNotExist(err) {
		plan.NewMetadata = true
	} else if err != nil {
		return plan, err
	} else {
		var existing projectInfo
		if err = yaml.Unmarshal(data, &existing); err != nil {
			return plan, err
		}
		if existing.Language == "" {
			return plan, fmt.Errorf("missing language in .nova.yaml")
		}
		if existing.PackageManager != "" {
			detected.PackageManager = existing.PackageManager
		}
		plan.Project = existing
	}
	has := func(path string) bool { return fileExists(filepath.Join(dir, path)) }
	if has(".env.example") {
		example, err := parseEnvFile(filepath.Join(dir, ".env.example"))
		if err != nil {
			return plan, err
		}
		env, err := parseEnvFile(filepath.Join(dir, ".env"))
		if err != nil && !os.IsNotExist(err) {
			return plan, err
		}
		for key := range example {
			if env[key] == "" && os.Getenv(key) == "" {
				plan.MissingEnv = append(plan.MissingEnv, key)
			}
		}
		sort.Strings(plan.MissingEnv)
	}
	add := func(argv ...string) { plan.Commands = append(plan.Commands, argv) }
	tools := map[string]bool{}
	switch detected.Language {
	case "node", "typescript":
		tools["node"] = true
		switch detected.PackageManager {
		case "npm":
			if has("package-lock.json") {
				add("npm", "ci")
			} else {
				add("npm", "install")
			}
		case "pnpm", "yarn", "bun":
			add(detected.PackageManager, "install")
		default:
			return plan, fmt.Errorf("unsupported package manager")
		}
	case "go":
		add("go", "mod", "download")
	case "rust":
		add("cargo", "fetch")
	case "python":
		tools["python3"] = true
		if has("requirements.txt") {
			if !has(".venv/bin/python") {
				add("python3", "-m", "venv", ".venv")
			}
			add("./.venv/bin/python", "-m", "pip", "install", "-r", "requirements.txt")
		}
	case "java":
		tools["java"] = true
	case "cpp":
		tools["cmake"] = true
	}
	if services {
		if detected.ComposeFile == "" {
			return plan, fmt.Errorf("--services requires a Compose file")
		}
		tools["podman"] = true
		add("podman-compose", "-f", detected.ComposeFile, "up", "-d")
	}
	for _, argv := range plan.Commands {
		if !strings.HasPrefix(argv[0], "./") {
			tools[argv[0]] = true
		}
	}
	for tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			plan.MissingTools = append(plan.MissingTools, tool)
		}
	}
	sort.Strings(plan.MissingTools)
	return plan, nil
}

func runOnboard(cmd *cobra.Command, args []string) error {
	dir := projectDir(args)
	dry, _ := cmd.Flags().GetBool("dry-run")
	yes, _ := cmd.Flags().GetBool("yes")
	services, _ := cmd.Flags().GetBool("services")
	plan, err := planOnboarding(dir, services)
	if err != nil {
		return err
	}
	machine := jsonMode(cmd)
	if !machine {
		fmt.Fprintf(cmd.OutOrStdout(), "Project: %s | create metadata: %t\n", plan.Project.Language, plan.NewMetadata)
		for _, argv := range plan.Commands {
			fmt.Fprintln(cmd.OutOrStdout(), strings.Join(argv, " "))
		}
		if len(plan.MissingTools) > 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "Missing tools:", strings.Join(plan.MissingTools, ", "))
		}
		if len(plan.MissingEnv) > 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "Unset environment keys:", strings.Join(plan.MissingEnv, ", "))
		}
	}
	if !dry && len(plan.MissingTools) == 0 {
		if !yes {
			if machine || nonInteractive {
				return fmt.Errorf("use --yes to apply or --dry-run to preview")
			}
			if err = confirmAction(cmd, "Apply this plan? Project dependencies may execute code."); err != nil {
				return err
			}
		}
		if plan.NewMetadata {
			if err = writeMetadata(dir, plan.Project); err != nil {
				return err
			}
		}
		for _, argv := range plan.Commands {
			child := exec.Command(argv[0], argv[1:]...)
			child.Dir = dir
			child.Stdout = cmd.ErrOrStderr()
			child.Stderr = cmd.ErrOrStderr()
			if err = child.Run(); err != nil {
				return fmt.Errorf("%s: %w", argv[0], err)
			}
		}
		plan.Applied = true
		if !machine {
			fmt.Fprintln(cmd.OutOrStdout(), "Onboarding plan completed.")
		}
	}
	if machine {
		if err = outputJSON(cmd, plan); err != nil {
			return err
		}
	}
	if !dry && len(plan.MissingTools) > 0 {
		return fmt.Errorf("missing tools: %s", strings.Join(plan.MissingTools, ", "))
	}
	return nil
}

func init() {
	c := &cobra.Command{Use: "onboard [path]", Short: "Check tools and environment, adopt and install dependencies", Args: cobra.MaximumNArgs(1), RunE: runOnboard}
	c.Flags().Bool("dry-run", false, "Preview without writing or launching project commands")
	c.Flags().BoolP("yes", "y", false, "Apply the plan without confirmation")
	c.Flags().Bool("services", false, "Start Compose services")
	addJSON(c)
	projectCmd.AddCommand(c)
}
