package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type NovaMetadata struct {
	Language    string `json:"language" yaml:"language"`
	Template    string `json:"template" yaml:"template"`
	CreatedAt   string `json:"created" yaml:"created"`
	NovaVersion string `json:"nova_version" yaml:"nova_version"`
	Version     string `json:"version,omitempty" yaml:"version,omitempty"`
}

var projectDoctorCmd = &cobra.Command{
	Use:   "doctor [path]",
	Short: "Check the health of the current project",
	Long: `project doctor reads this project's .nova.yaml metadata (written by
'nova init' / 'nova project init') to determine its language and template, then runs
checks relevant to that specific project — e.g. whether dependencies are
installed, config files are valid, and required tools exist.`,
	RunE: runProjectDoctor,
}

func init() {
	projectCmd.AddCommand(projectDoctorCmd)
}

func runProjectDoctor(cmd *cobra.Command, args []string) error {
	report := healthReport{machine: jsonMode(cmd), Status: "ok", Checks: []checkResult{}}
	machine := jsonMode(cmd)
	green := color.New(color.FgGreen)
	red := color.New(color.FgRed)
	yellow := color.New(color.FgYellow)
	cyan := color.New(color.FgCyan)

	var dest string
	if len(args) <= 0 {
		dest = "./"
	} else {
		dest = args[0]
	}

	info, err := os.Stat(dest)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("Destination directory '%s' does not exist or is not a directory", dest)
	}

	metadataPath := filepath.Join(dest, ".nova.yaml")
	metadataBytes, err := os.ReadFile(metadataPath)
	if err != nil {
		return fmt.Errorf("Could not read metadata file '%s' (is this a Nova project?)", metadataPath)
	}

	var metadataYaml NovaMetadata
	if err := yaml.Unmarshal(metadataBytes, &metadataYaml); err != nil {
		return fmt.Errorf("Could not parse metadata file: %v", err)
	}
	pinnedVer := strings.TrimSpace(metadataYaml.Version)
	if !machine {
		cyan.Println("========== Running Project Health Checks ==========")
		fmt.Printf("Project Path : %s\n", dest)
		fmt.Printf("Language     : %s\n", metadataYaml.Language)
		fmt.Printf("Template     : %s\n", metadataYaml.Template)
		fmt.Printf("Created At   : %s\n", metadataYaml.CreatedAt)
		fmt.Printf("Nova Version : %s\n", metadataYaml.NovaVersion)
		if pinnedVer != "" {
			fmt.Printf("Pinned Ver   : %s\n", pinnedVer)
		}
		fmt.Println("---------------------------------------------------")
	}

	passed := 0
	warnings := 0
	failed := 0

	// 1. General Checks
	report.check("ok", green, "SUCCESS", ".nova.yaml metadata valid")
	passed++

	gitDir := filepath.Join(dest, ".git")
	if dirExists(gitDir) {
		report.check("ok", green, "SUCCESS", "Git repository initialized (.git)")
		passed++
	} else {
		report.check("warning", yellow, "WARNING", "Git repository not initialized (run 'git init')")
		warnings++
	}

	// 2. Language-Specific Checks
	lang := strings.ToLower(strings.TrimSpace(metadataYaml.Language))

	if !machine {
		cyan.Printf("\nChecking %s project requirements:\n", lang)
	}

	switch lang {
	case "go", "golang":
		// Check go compiler
		if ver, ok := getToolVersion("go", "version"); ok {
			report.check("ok", green, "SUCCESS", "Go runtime: %s\n", ver)
			passed++
		} else {
			report.check("failed", red, "FAILED", "Go compiler ('go') not found in PATH")
			failed++
		}

		// Check go.mod
		goModPath := filepath.Join(dest, "go.mod")
		if fileExists(goModPath) {
			report.check("ok", green, "SUCCESS", "go.mod file found")
			passed++

			// Run go mod verify
			vCmd := exec.Command("go", "mod", "verify")
			vCmd.Dir = dest
			if err := vCmd.Run(); err == nil {
				report.check("ok", green, "SUCCESS", "Go module dependencies verified (go mod verify)")
				passed++
			} else {
				report.check("warning", yellow, "WARNING", "Go module verification warning (run 'go mod tidy')")
				warnings++
			}
		} else {
			report.check("failed", red, "FAILED", "go.mod missing in project root")
			failed++
		}

	case "node", "javascript", "js", "typescript", "ts", "next.js", "next", "vite":
		// Check node runtime
		if ver, ok := getToolVersion("node", "-v"); ok {
			report.check("ok", green, "SUCCESS", "Node.js runtime: %s\n", ver)
			passed++
		} else {
			report.check("failed", red, "FAILED", "Node.js ('node') not found in PATH")
			failed++
		}

		// Check package manager
		var pkgMgr string
		for _, pm := range []string{"npm", "pnpm", "yarn", "bun"} {
			if _, ok := getToolVersion(pm, "-v"); ok {
				pkgMgr = pm
				break
			}
		}
		if pkgMgr != "" {
			report.check("ok", green, "SUCCESS", "Package manager found: %s\n", pkgMgr)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "No Node package manager (npm/yarn/pnpm/bun) found in PATH")
			warnings++
		}

		// Check package.json
		pkgJsonPath := filepath.Join(dest, "package.json")
		if fileExists(pkgJsonPath) {
			report.check("ok", green, "SUCCESS", "package.json found")
			passed++
		} else {
			report.check("failed", red, "FAILED", "package.json missing in project root")
			failed++
		}

		// Check node_modules
		nodeModulesPath := filepath.Join(dest, "node_modules")
		if dirExists(nodeModulesPath) {
			report.check("ok", green, "SUCCESS", "node_modules directory present")
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "node_modules missing (run 'npm install')")
			warnings++
		}

	case "python", "python3", "py":
		// Check python interpreter
		pyBin := "python3"
		ver, ok := getToolVersion("python3", "--version")
		if !ok {
			pyBin = "python"
			ver, ok = getToolVersion("python", "--version")
		}
		if ok {
			report.check("ok", green, "SUCCESS", "Python interpreter (%s): %s\n", pyBin, ver)
			passed++
		} else {
			report.check("failed", red, "FAILED", "Python interpreter ('python3' / 'python') not found in PATH")
			failed++
		}

		// Check dependency manifest
		var manifest string
		for _, m := range []string{"requirements.txt", "pyproject.toml", "Pipfile", "setup.py"} {
			if fileExists(filepath.Join(dest, m)) {
				manifest = m
				break
			}
		}
		if manifest != "" {
			report.check("ok", green, "SUCCESS", "Dependency manifest found (%s)\n", manifest)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "No Python dependency manifest found (requirements.txt / pyproject.toml)")
			warnings++
		}

		// Check virtual environment
		var venvDir string
		for _, v := range []string{".venv", "venv", "env"} {
			if dirExists(filepath.Join(dest, v)) {
				venvDir = v
				break
			}
		}
		if venvDir != "" {
			report.check("ok", green, "SUCCESS", "Virtual environment present (%s/)\n", venvDir)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "Virtual environment missing (consider creating .venv)")
			warnings++
		}

	case "rust", "rustc":
		// Check rustc compiler
		if ver, ok := getToolVersion("rustc", "--version"); ok {
			report.check("ok", green, "SUCCESS", "Rust compiler: %s\n", ver)
			passed++
		} else {
			report.check("failed", red, "FAILED", "Rust compiler ('rustc') not found in PATH")
			failed++
		}

		// Check Cargo manifest
		cargoPath := filepath.Join(dest, "Cargo.toml")
		if fileExists(cargoPath) {
			report.check("ok", green, "SUCCESS", "Cargo.toml file found")
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "Cargo.toml missing in project root")
			warnings++
		}

	case "java":
		// Check java & javac
		if ver, ok := getToolVersion("java", "-version"); ok {
			report.check("ok", green, "SUCCESS", "Java runtime: %s\n", ver)
			passed++
		} else {
			report.check("failed", red, "FAILED", "Java runtime ('java') not found in PATH")
			failed++
		}

		if _, ok := getToolVersion("javac", "-version"); ok {
			report.check("ok", green, "SUCCESS", "Java compiler ('javac') found in PATH")
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "Java compiler ('javac') not found in PATH")
			warnings++
		}

		// Check build file
		var buildFile string
		for _, bf := range []string{"pom.xml", "build.gradle", "build.gradle.kts"} {
			if fileExists(filepath.Join(dest, bf)) {
				buildFile = bf
				break
			}
		}
		if buildFile != "" {
			report.check("ok", green, "SUCCESS", "Java build file found (%s)\n", buildFile)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "No Java build file found (pom.xml / build.gradle)")
			warnings++
		}

	case "c", "c++", "cpp":
		// Check compiler
		var compiler string
		for _, comp := range []string{"gcc", "g++", "clang", "clang++"} {
			if _, ok := getToolVersion(comp, "--version"); ok {
				compiler = comp
				break
			}
		}
		if compiler != "" {
			report.check("ok", green, "SUCCESS", "C/C++ compiler found (%s)\n", compiler)
			passed++
		} else {
			report.check("failed", red, "FAILED", "No C/C++ compiler (gcc/g++/clang) found in PATH")
			failed++
		}

		// Check build tool
		var buildTool string
		for _, bt := range []string{"make", "cmake", "ninja"} {
			if _, ok := getToolVersion(bt, "--version"); ok {
				buildTool = bt
				break
			}
		}
		if buildTool != "" {
			report.check("ok", green, "SUCCESS", "Build tool found (%s)\n", buildTool)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "No build tool (make/cmake/ninja) found in PATH")
			warnings++
		}

		// Check Makefile / CMakeLists.txt
		var configFile string
		for _, cf := range []string{"Makefile", "makefile", "CMakeLists.txt"} {
			if fileExists(filepath.Join(dest, cf)) {
				configFile = cf
				break
			}
		}
		if configFile != "" {
			report.check("ok", green, "SUCCESS", "Build configuration found (%s)\n", configFile)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "No build configuration file found (Makefile / CMakeLists.txt)")
			warnings++
		}

	default:

		if !machine {
			cyan.Printf("  No extra checks registered for language '%s'\n", lang)
		}
	}

	// 3. Version Drift Check (if version is pinned in .nova.yaml)
	if pinnedVer != "" {

		if !machine {
			cyan.Printf("\nChecking toolchain version alignment (pinned: %s):\n", pinnedVer)
		}
		rawActive, parsedActive, found := getActiveLanguageVersion(lang)
		if !found {
			report.check("warning", yellow, "WARNING", "Cannot check version drift: toolchain for '%s' not found in PATH\n", lang)
			warnings++
		} else if isVersionMatched(parsedActive, pinnedVer) {
			report.check("ok", green, "SUCCESS", "Toolchain version matched pinned version (%s)\n", pinnedVer)
			passed++
		} else {
			report.check("warning", yellow, "WARNING", "Toolchain version mismatch for %s: pinned %s vs active %s\n", lang, pinnedVer, rawActive)

			if !machine {
				fmt.Printf("            To fix: %s\n", getVersionFixAdvice(lang, pinnedVer))
			}
			warnings++
		}
	}
	if !machine {
		fmt.Println("\n---------------------------------------------------")
	}
	if machine {
		report.Project = &metadataYaml
		if err := outputJSON(cmd, report); err != nil {
			return err
		}
	}
	if failed > 0 {

		if !machine {
			red.Printf("Project Doctor finished: %d passed, %d warning(s), %d failed\n", passed, warnings, failed)
		}
		return fmt.Errorf("%d project checks failed", failed)
	} else if warnings > 0 {

		if !machine {
			yellow.Printf("Project Doctor finished: %d passed, %d warning(s), %d failed\n", passed, warnings, failed)
		}
	} else {

		if !machine {
			green.Printf("Project Doctor finished: %d passed, %d warning(s), %d failed\n", passed, warnings, failed)
		}
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func getToolVersion(name string, flag string) (string, bool) {
	_, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	out, err := exec.Command(name, flag).CombinedOutput()
	if err != nil && len(out) == 0 {
		return "", false
	}
	str := strings.TrimSpace(string(out))
	lines := strings.Split(str, "\n")
	if len(lines) > 0 {
		return strings.TrimSpace(lines[0]), true
	}
	return "", true
}

// getActiveLanguageVersion queries the active version string for a given language.
func getActiveLanguageVersion(lang string) (raw string, parsed string, ok bool) {
	switch lang {
	case "go", "golang":
		if ver, found := getToolVersion("go", "version"); found {
			return ver, parseVersionString(ver, "go"), true
		}
	case "node", "javascript", "js", "typescript", "ts", "next.js", "next", "vite":
		if ver, found := getToolVersion("node", "-v"); found {
			return ver, parseVersionString(ver, "node"), true
		}
	case "python", "python3", "py":
		if ver, found := getToolVersion("python3", "--version"); found {
			return ver, parseVersionString(ver, "python"), true
		}
		if ver, found := getToolVersion("python", "--version"); found {
			return ver, parseVersionString(ver, "python"), true
		}
	case "rust", "rustc":
		if ver, found := getToolVersion("rustc", "--version"); found {
			return ver, parseVersionString(ver, "rust"), true
		}
	}
	return "", "", false
}

// parseVersionString extracts a clean version string from raw tool version output.
func parseVersionString(raw string, lang string) string {
	raw = strings.TrimSpace(raw)
	switch lang {
	case "go", "golang":
		for _, part := range strings.Fields(raw) {
			if strings.HasPrefix(part, "go1.") || strings.HasPrefix(part, "go2.") {
				return strings.TrimPrefix(part, "go")
			}
		}
		if strings.HasPrefix(raw, "go") {
			return strings.TrimPrefix(raw, "go")
		}
		return raw
	case "node", "javascript", "js", "typescript", "ts", "next.js", "next", "vite":
		return strings.TrimPrefix(raw, "v")
	case "python", "python3", "py":
		return strings.TrimPrefix(raw, "Python ")
	case "rust", "rustc":
		parts := strings.Fields(raw)
		if len(parts) >= 2 && parts[0] == "rustc" {
			return parts[1]
		}
		return raw
	default:
		return strings.TrimPrefix(raw, "v")
	}
}

// isVersionMatched checks if the active version matches the pinned version.
func isVersionMatched(active string, pinned string) bool {
	normActive := strings.TrimPrefix(strings.TrimSpace(active), "v")
	normPinned := strings.TrimPrefix(strings.TrimSpace(pinned), "v")
	if normActive == normPinned {
		return true
	}
	if strings.HasPrefix(normActive, normPinned+".") || strings.HasPrefix(normActive, normPinned) {
		return true
	}
	return false
}

// getVersionFixAdvice returns the community version manager command to fix a version mismatch.
func getVersionFixAdvice(lang string, pinnedVersion string) string {
	pinned := strings.TrimSpace(pinnedVersion)
	switch lang {
	case "node", "javascript", "js", "typescript", "ts", "next.js", "next", "vite":
		return fmt.Sprintf("nvm install %s && nvm use %s", pinned, pinned)
	case "python", "python3", "py":
		return fmt.Sprintf("pyenv install %s && pyenv local %s", pinned, pinned)
	case "go", "golang":
		return fmt.Sprintf("g use %s (or goenv local %s)", pinned, pinned)
	case "rust", "rustc":
		return fmt.Sprintf("rustup override set %s", pinned)
	default:
		return fmt.Sprintf("Use community version manager to install and set %s", pinned)
	}
}
