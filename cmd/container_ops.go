/*
Copyright © 2026 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var (
	psAll      bool
	logsFollow bool
)

// psCmd represents nova container ps
var psCmd = &cobra.Command{
	Use:   "ps",
	Short: "List containers using Podman",
	Long:  `Displays running containers by executing 'podman ps'. Use -a to show all containers including stopped ones.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := ContainerPsConfig{All: psAll}
		podmanArgs := BuildPodmanPsArgs(cfg)
		if jsonMode(cmd) {
			podmanArgs = append(podmanArgs, "--format", "json")
		}

		err := CheckPodmanInstalled()
		if err != nil {
			return err
		}

		out, err := RunPodmanCommand(podmanArgs, false)
		if err != nil {
			return fmt.Errorf("listing containers: %w", err)
		}

		if jsonMode(cmd) {
			var rows []json.RawMessage
			if err := json.Unmarshal([]byte(out), &rows); err != nil {
				return err
			}
			if rows == nil {
				rows = []json.RawMessage{}
			}
			return outputJSON(cmd, rows)
		}
		if out != "" {
			fmt.Println(out)
		} else {
			fmt.Println("No containers found.")
		}
		return nil
	},
}

// stopCmd represents nova container stop
var stopCmd = &cobra.Command{
	Use:   "stop [container_id_or_name]",
	Short: "Stop a running container using Podman",
	Long:  `Stops one or more running containers using 'podman stop'.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		var target string
		if len(args) > 0 {
			target = args[0]
		}

		if strings.TrimSpace(target) == "" {
			err := ask(cmd, "target", &survey.Input{
				Message: "Container name or ID to stop:",
			}, &target)
			if err != nil {
				return err
			}
			target = strings.TrimSpace(target)
		}

		if target == "" {
			return fmt.Errorf("Container ID or name is required")
		}

		podmanArgs := BuildPodmanStopArgs(target)

		err := CheckPodmanInstalled()
		if err != nil {
			return err
		}

		out, err := RunPodmanCommand(podmanArgs, false)
		if err != nil {
			return fmt.Errorf("stopping container '%s': %w", target, err)
		}

		fmt.Printf("✓ Stopped container: %s\n", out)
		return nil
	},
}

// logsCmd represents nova container logs
var logsCmd = &cobra.Command{
	Use:   "logs [container_id_or_name]",
	Short: "Fetch logs of a container using Podman",
	Long:  `Fetches and streams logs from a container using 'podman logs'. Supports -f/--follow flag.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		var target string
		if len(args) > 0 {
			target = args[0]
		}

		if strings.TrimSpace(target) == "" {
			err := ask(cmd, "target", &survey.Input{
				Message: "Container name or ID to view logs:",
			}, &target)
			if err != nil {
				return err
			}
			target = strings.TrimSpace(target)
		}

		if target == "" {
			return fmt.Errorf("Container ID or name is required")
		}

		tail, _ := cmd.Flags().GetInt("tail")
		if tail < -1 {
			return fmt.Errorf("tail must be nonnegative or -1")
		}
		cfg := ContainerLogsConfig{
			ContainerID: target,
			Follow:      logsFollow,
		}

		if tail >= 0 {
			cfg.Tail = &tail
		}
		podmanArgs := BuildPodmanLogsArgs(cfg)

		err := CheckPodmanInstalled()
		if err != nil {
			return err
		}

		if logsFollow {
			_, err = RunPodmanCommand(podmanArgs, true)
			if err != nil {
				return fmt.Errorf("reading container logs: %w", err)
			}
		} else {
			out, err := RunPodmanCommand(podmanArgs, false)
			if err != nil {
				return fmt.Errorf("reading container logs: %w", err)
			}
			if out != "" {
				fmt.Println(out)
			}
		}
		return nil
	},
}

func init() {
	psCmd.Flags().BoolVarP(&psAll, "all", "a", false, "Show all containers (default shows just running)")
	logsCmd.Flags().Int("tail", -1, "Show the last N lines (-1 for all)")
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", false, "Follow log output in real time")

	containerCmd.AddCommand(psCmd)
	containerCmd.AddCommand(stopCmd)
	containerCmd.AddCommand(logsCmd)
}
