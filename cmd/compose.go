/*
Copyright © 2026 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type ServiceConfig struct {
	Image       string             `yaml:"image,omitempty"`
	Build       string             `yaml:"build,omitempty"`
	Ports       []string           `yaml:"ports,omitempty"`
	Environment map[string]string  `yaml:"environment,omitempty"`
	DependsOn   []string           `yaml:"depends_on,omitempty"`
	Volumes     []string           `yaml:"volumes,omitempty"`
	Networks    []string           `yaml:"networks,omitempty"`
	Restart     string             `yaml:"restart,omitempty"`
	Healthcheck *HealthcheckConfig `yaml:"healthcheck,omitempty"`
	Command     string             `yaml:"command,omitempty"`
}

type HealthcheckConfig struct {
	Test     []string `yaml:"test"`
	Interval string   `yaml:"interval"`
	Timeout  string   `yaml:"timeout"`
	Retries  int      `yaml:"retries"`
}

type ComposeConfig struct {
	Version  string                   `yaml:"version"`
	Services map[string]ServiceConfig `yaml:"services"`
	Volumes  map[string]interface{}   `yaml:"volumes,omitempty"`
	Networks map[string]interface{}   `yaml:"networks,omitempty"`
}

// GenerateCompose generates valid docker-compose YAML from ComposeConfig
func GenerateCompose(cfg ComposeConfig) string {
	if cfg.Version == "" {
		cfg.Version = "3.8"
	}
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return ""
	}
	return string(out)
}

// composeCmd represents the compose command
var composeCmd = &cobra.Command{
	Use:   "compose",
	Short: "Generate a docker-compose.yml file interactively",
	Long:  `Compose interactively creates a docker-compose.yml file with services, ports, environment variables, and dependencies.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		var countStr string
		err := ask(cmd, "count", &survey.Input{
			Message: "How many services to configure?",
			Default: "1",
		}, &countStr)
		if err != nil {
			return err
		}

		numServices, err := strconv.Atoi(strings.TrimSpace(countStr))
		if err != nil || numServices < 1 {
			numServices = 1
		}

		cfg := ComposeConfig{
			Version:  "3.8",
			Services: make(map[string]ServiceConfig),
		}

		var createdNames []string

		for i := 0; i < numServices; i++ {
			fmt.Printf("\n--- Service %d of %d ---\n", i+1, numServices)

			var name string
			defaultName := fmt.Sprintf("service%d", i+1)
			if i == 0 {
				defaultName = "web"
			}
			err := ask(cmd, "name", &survey.Input{
				Message: "Service name:",
				Default: defaultName,
			}, &name)
			if err != nil {
				return err
			}
			name = strings.TrimSpace(name)

			var sourceChoice string
			err = ask(cmd, "source", &survey.Select{
				Message: "Source type for service:",
				Options: []string{"Base Image", "Local Build Context (.)"},
				Default: "Base Image",
			}, &sourceChoice)
			if err != nil {
				return err
			}

			svc := ServiceConfig{}

			if sourceChoice == "Local Build Context (.)" {
				svc.Build = "."
			} else {
				var image string
				err := ask(cmd, "image", &survey.Input{
					Message: "Base image (e.g. node:20-alpine, postgres:15):",
				}, &image)
				if err != nil {
					return err
				}
				svc.Image = strings.TrimSpace(image)
			}

			var portsStr string
			err = ask(cmd, "ports", &survey.Input{
				Message: "Port mappings (comma-separated, e.g. 3000:3000, leave blank if none):",
			}, &portsStr)
			if err != nil {
				return err
			}
			portsStr = strings.TrimSpace(portsStr)
			if portsStr != "" {
				rawPorts := strings.Split(portsStr, ",")
				for _, p := range rawPorts {
					p = strings.TrimSpace(p)
					if p != "" {
						svc.Ports = append(svc.Ports, p)
					}
				}
			}

			var envCountStr string
			err = ask(cmd, "env-count", &survey.Input{
				Message: "How many environment variables for this service?",
				Default: "0",
			}, &envCountStr)
			if err != nil {
				return err
			}
			envCount, _ := strconv.Atoi(strings.TrimSpace(envCountStr))
			if envCount > 0 {
				svc.Environment = make(map[string]string)
				for k := 0; k < envCount; k++ {
					var kvStr string
					err := ask(cmd, "env", &survey.Input{
						Message: fmt.Sprintf("Environment variable #%d (KEY=VALUE):", k+1),
					}, &kvStr)
					if err != nil {
						return err
					}
					kvStr = strings.TrimSpace(kvStr)
					if kvStr != "" {
						parts := strings.SplitN(kvStr, "=", 2)
						if len(parts) == 2 {
							svc.Environment[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
						} else {
							svc.Environment[parts[0]] = ""
						}
					}
				}
			}

			if len(createdNames) > 0 {
				var deps []string
				err := ask(cmd, "deps", &survey.MultiSelect{
					Message: "Select dependencies (depends_on):",
					Options: createdNames,
				}, &deps)
				if err != nil {
					return err
				}
				if len(deps) > 0 {
					svc.DependsOn = deps
				}
			}

			// Volumes
			var volumesStr string
			err = ask(cmd, "volumes", &survey.Input{
				Message: "Volume mounts (comma-separated host:container, e.g. ./data:/var/lib/data, leave blank if none):",
			}, &volumesStr)
			if err != nil {
				return err
			}
			if strings.TrimSpace(volumesStr) != "" {
				for _, v := range strings.Split(volumesStr, ",") {
					v = strings.TrimSpace(v)
					if v != "" {
						svc.Volumes = append(svc.Volumes, v)
					}
				}
			}

			// Restart policy
			var restart string
			err = ask(cmd, "restart", &survey.Select{
				Message: "Restart policy:",
				Options: []string{"no", "always", "on-failure", "unless-stopped"},
				Default: "unless-stopped",
			}, &restart)
			if err != nil {
				return err
			}
			if restart != "no" {
				svc.Restart = restart
			}

			// Healthcheck
			var addHealth bool
			err = ask(cmd, "add-health", &survey.Confirm{
				Message: "Add healthcheck?",
				Default: false,
			}, &addHealth)
			if err != nil {
				return err
			}
			if addHealth {
				var healthCmd string
				if err := ask(cmd, "health-cmd", &survey.Input{
					Message: "Healthcheck command (e.g. curl -f http://localhost:3000/health):",
					Default: "curl -f http://localhost:3000/health || exit 1",
				}, &healthCmd); err != nil {
					return err
				}
				if strings.TrimSpace(healthCmd) != "" {
					svc.Healthcheck = &HealthcheckConfig{
						Test:     []string{"CMD-SHELL", healthCmd},
						Interval: "30s",
						Timeout:  "10s",
						Retries:  3,
					}
				}
			}

			cfg.Services[name] = svc
			createdNames = append(createdNames, name)
		}

		composeYaml := GenerateCompose(cfg)
		err = os.WriteFile("docker-compose.yml", []byte(composeYaml), 0644)
		if err != nil {
			return fmt.Errorf("writing docker-compose.yml: %w", err)
		}

		fmt.Println("✓ docker-compose.yml generated at ./docker-compose.yml")
		return nil
	},
}

func init() {
	containerCmd.AddCommand(composeCmd)
}
