package cmd

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

type listener struct {
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"`
	Address   string `json:"address"`
	Name      string `json:"name"`
	PID       int    `json:"pid,omitempty"`
	Container string `json:"container_id,omitempty"`
	Source    string `json:"source"`
}

var ownerPattern = regexp.MustCompile(`\("([^"]+)",pid=(\d+)`)

func parseSockets(data string) []listener {
	var result []listener
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		addr, number, err := net.SplitHostPort(f[4])
		if err != nil {
			continue
		}
		port, err := strconv.Atoi(number)
		if err != nil || port < 1 {
			continue
		}
		l := listener{Port: port, Protocol: f[0], Address: addr, Source: "host", Name: "unknown"}
		owners := ownerPattern.FindAllStringSubmatch(line, -1)
		if len(owners) == 0 {
			result = append(result, l)
		}
		for _, o := range owners {
			l.Name = o[1]
			l.PID, _ = strconv.Atoi(o[2])
			result = append(result, l)
		}
	}
	return result
}

func parseMappings(data []byte) ([]listener, error) {
	var rows []struct {
		ID    string
		Names []string
		Ports []struct {
			HostPort int    `json:"host_port"`
			HostIP   string `json:"host_ip"`
			Protocol string
			Range    int
		}
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	var results []listener
	for _, row := range rows {
		name := row.ID
		if len(row.Names) > 0 {
			name = row.Names[0]
		}
		for _, binding := range row.Ports {
			if binding.HostPort < 1 || binding.HostPort > 65535 {
				continue
			}
			for i := 0; i < max(1, binding.Range) && binding.HostPort+i <= 65535; i++ {
				results = append(results, listener{Port: binding.HostPort + i, Protocol: binding.Protocol, Address: binding.HostIP, Name: name, Container: row.ID, Source: "podman"})
			}
		}
	}
	return results, nil
}

func listeners(cmd *cobra.Command, filter int, free bool) ([]listener, error) {
	out, err := exec.Command("ss", "-H", "-ltnup").Output()
	if err != nil {
		return nil, fmt.Errorf("listing sockets (install iproute2): %w", err)
	}
	rows := parseSockets(string(out))
	if _, err := exec.LookPath("podman"); err == nil {
		data, err := exec.Command("podman", "ps", "--format", "json").Output()
		var bindings []listener
		if err == nil {
			bindings, err = parseMappings(data)
		}
		if err != nil {
			if free {
				return nil, fmt.Errorf("cannot verify Podman bindings: %w", err)
			}
			cmd.PrintErrln("Warning: Podman bindings unavailable:", err)
		}
		rows = append(rows, bindings...)
	}
	selected := []listener{}
	for _, row := range rows {
		if filter == 0 || row.Port == filter {
			selected = append(selected, row)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool { return selected[i].Port < selected[j].Port })
	return selected, nil
}

func uniqueOwner(rows []listener) (listener, error) {
	var owner listener
	for _, l := range rows {
		// Common rootless port forwarders belong to Podman, never signal them directly.
		if l.Source == "host" && (l.Name == "rootlessport" || l.Name == "pasta" || l.Name == "slirp4netns") {
			continue
		}
		if l.Source == "host" && (l.PID <= 1 || l.PID == os.Getpid() || l.PID == os.Getppid()) || l.Source == "podman" && l.Container == "" {
			return listener{}, fmt.Errorf("cannot safely identify the owner")
		}
		if owner.Source != "" && (l.PID != owner.PID || l.Container != owner.Container) {
			return listener{}, fmt.Errorf("multiple owners, select one manually")
		}
		owner = l
	}
	if owner.Source == "" {
		return owner, fmt.Errorf("no identifiable owner")
	}
	return owner, nil
}

func runPorts(cmd *cobra.Command, args []string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("ports requires Linux and iproute2")
	}
	filter := 0
	if len(args) > 0 {
		var err error
		filter, err = strconv.Atoi(args[0])
		if err != nil || filter < 1 || filter > 65535 {
			return fmt.Errorf("port must be 1–65535")
		}
	}
	free, _ := cmd.Flags().GetBool("free")
	if free && (filter == 0 || jsonMode(cmd) || nonInteractive) {
		return fmt.Errorf("--free requires one port and interactive confirmation")
	}
	rows, err := listeners(cmd, filter, free)
	if err != nil {
		return err
	}
	if jsonMode(cmd) {
		return outputJSON(cmd, rows)
	}
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "PORT\tPROTO\tADDRESS\tOWNER\tPID\tSOURCE")
	for _, l := range rows {
		pid := "-"
		if l.PID != 0 {
			pid = strconv.Itoa(l.PID)
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", l.Port, l.Protocol, l.Address, l.Name, pid, l.Source)
	}
	if err = w.Flush(); err != nil {
		return err
	}
	if !free {
		return nil
	}
	owner, err := uniqueOwner(rows)
	if err != nil {
		return err
	}
	label := fmt.Sprintf("process %s (PID %d)", owner.Name, owner.PID)
	if owner.Container != "" {
		label = "Podman container " + owner.Name
	}
	if err = confirmAction(cmd, "Stop the entire "+label+"?"); err != nil {
		return err
	}
	current, err := listeners(cmd, filter, true)
	if err != nil {
		return err
	}
	again, err := uniqueOwner(current)
	if err != nil || again != owner {
		return fmt.Errorf("ownership changed, cancelled")
	}
	if owner.Container != "" {
		_, err = RunPodmanCommand([]string{"stop", owner.Container}, false)
		return err
	}
	process, err := os.FindProcess(owner.PID)
	if err != nil {
		return err
	}
	defer process.Release()
	return process.Signal(syscall.SIGTERM)
}

func init() {
	c := &cobra.Command{Use: "ports [port]", Short: "Show Linux listening sockets and published Podman ports", Args: cobra.MaximumNArgs(1), RunE: runPorts}
	addJSON(c)
	c.Flags().Bool("free", false, "Confirm stopping a single identified owner")
	rootCmd.AddCommand(c)
}
