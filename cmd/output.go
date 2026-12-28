package cmd

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

func addJSON(cmd *cobra.Command) {
	cmd.Flags().Bool("json", false, "Write machine-readable JSON to stdout")
}
func jsonMode(cmd *cobra.Command) bool { v, _ := cmd.Flags().GetBool("json"); return v }
func outputJSON(cmd *cobra.Command, data any) error {
	return json.NewEncoder(cmd.OutOrStdout()).Encode(data)
}

type checkResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}
type healthReport struct {
	machine bool
	Status  string        `json:"status"`
	Checks  []checkResult `json:"checks"`
	Project *NovaMetadata `json:"project,omitempty"`
}

func (r *healthReport) check(status string, style *color.Color, label, format string, args ...any) {
	message := strings.TrimSpace(fmt.Sprintf(format, args...))
	if !r.machine {
		style.Printf("  [%s] %s\n", label, message)
		return
	}
	r.Checks = append(r.Checks, checkResult{status, message})
	if status == "failed" || r.Status == "ok" {
		r.Status = status
	}
}

func resourcesJSON(cmd *cobra.Command) error {
	resources := map[string]uint64{}
	for _, query := range []struct {
		args  []string
		names []string
	}{
		{[]string{"nproc"}, []string{"cpu_count"}},
		{[]string{"free", "-b"}, []string{"memory_total_bytes", "memory_used_bytes", "memory_free_bytes"}},
		{[]string{"df", "-B1", "--output=size,used,avail", "/"}, []string{"disk_total_bytes", "disk_used_bytes", "disk_available_bytes"}},
	} {
		out, err := exec.Command(query.args[0], query.args[1:]...).Output()
		if err != nil {
			return fmt.Errorf("%s: %w", query.args[0], err)
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		fields := strings.Fields(lines[0])
		if len(query.names) > 1 {
			if len(lines) < 2 {
				return fmt.Errorf("missing output from %s", query.args[0])
			}
			fields = strings.Fields(lines[1])
			if query.args[0] == "free" && len(fields) > 0 {
				fields = fields[1:]
			}
		}
		for i, key := range query.names {
			if i >= len(fields) {
				return fmt.Errorf("missing %s", key)
			}
			v, err := strconv.ParseUint(fields[i], 10, 64)
			if err != nil {
				return err
			}
			resources[key] = v
		}
	}
	return outputJSON(cmd, resources)
}

func init() {
	for _, c := range []*cobra.Command{doctorCmd, projectDoctorCmd, systemResourcesCmd, psCmd} {
		addJSON(c)
	}
}
