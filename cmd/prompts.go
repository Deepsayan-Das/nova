package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

var nonInteractive bool
var positions map[string]int

func confirmAction(cmd *cobra.Command, message string) error {
	if nonInteractive {
		return fmt.Errorf("confirmation required")
	}
	fmt.Fprint(cmd.OutOrStdout(), message+" [y/N] ")
	line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "yes", "y":
		return nil
	}
	return fmt.Errorf("cancelled")
}

func ask(cmd *cobra.Command, key string, prompt survey.Prompt, dest any) error {
	flag := cmd.Flags().Lookup(key)
	if !nonInteractive && (flag == nil || !flag.Changed) {
		return survey.AskOne(prompt, dest)
	}
	var value string
	supplied := flag != nil && flag.Changed
	if supplied {
		if flag.Value.Type() == "stringArray" {
			values, _ := cmd.Flags().GetStringArray(key)
			i := positions[key]
			positions[key]++
			if i >= len(values) {
				return fmt.Errorf("missing value #%d for --%s", i+1, key)
			}
			value = values[i]
		} else {
			value = flag.Value.String()
		}
	}
	switch p := prompt.(type) {
	case *survey.Input:
		if !supplied {
			value = p.Default
		}
		if strings.TrimSpace(value) == "" {
			switch key {
			case "namespace", "version", "entry-cmd", "ports", "volumes", "port-answer", "name-answer", "labels", "storage-class", "cmd", "description":
			default:
				return fmt.Errorf("provide --%s (%s)", key, p.Message)
			}
		}
		switch key {
		case "port", "container-port", "service-port", "replicas", "count", "env-count", "min", "max", "cpu", "mem", "backoff", "comp", "parallel":
			n, err := strconv.Atoi(value)
			if err != nil || n < 0 || (key == "count" && n == 0) {
				return fmt.Errorf("invalid --%s", key)
			}
			if strings.HasSuffix(key, "port") && ((n == 0 && cmd.Name() != "daemonset" && cmd.Name() != "netpol") || n > 65535) {
				return fmt.Errorf("invalid --%s", key)
			}
		}
	case *survey.Password:
		secret, ok := os.LookupEnv(value)
		if !ok || value == "" {
			return fmt.Errorf("provide --value-env with the name of a set environment variable")
		}
		value = secret
	case *survey.Confirm:
		if !supplied {
			*dest.(*bool) = p.Default
			return nil
		}
		b, err := strconv.ParseBool(value)
		if err != nil {
			return err
		}
		*dest.(*bool) = b
		return nil
	case *survey.Select:
		if !supplied {
			value, _ = p.Default.(string)
		}
		for _, option := range p.Options {
			if strings.EqualFold(value, option) {
				*dest.(*string) = option
				return nil
			}
		}
		return fmt.Errorf("choose --%s from %s", key, strings.Join(p.Options, ", "))
	case *survey.MultiSelect:
		if value == "" {
			return nil
		}
		*dest.(*[]string) = strings.Split(value, ",")
		return nil
	default:
		return fmt.Errorf("unsupported prompt --%s", key)
	}
	*dest.(*string) = value
	return nil
}

// Bind named questions to their struct fields without changing interactive defaults.
func askForm(cmd *cobra.Command, questions []*survey.Question, fields map[string]any) error {
	for _, q := range questions {
		key := strings.ReplaceAll(q.Name, "_", "-")
		if key == "base-image" {
			key = "language"
		}
		dest, ok := fields[q.Name]
		if !ok {
			return fmt.Errorf("unknown question %s", q.Name)
		}
		if err := ask(cmd, key, q.Prompt, dest); err != nil {
			return err
		}
	}
	return nil
}

func bindAnswers(cmd *cobra.Command, stringsList, boolList, repeatList string) {
	for _, key := range strings.Fields(stringsList) {
		cmd.Flags().String(key, "", "Set "+strings.ReplaceAll(key, "-", " "))
	}
	for _, key := range strings.Fields(boolList) {
		cmd.Flags().Bool(key, false, "Set "+strings.ReplaceAll(key, "-", " "))
	}
	for _, key := range strings.Fields(repeatList) {
		cmd.Flags().StringArray(key, nil, "Set "+strings.ReplaceAll(key, "-", " ")+" (repeat in prompt order)")
	}
}

func init() {
	bindAnswers(ciCmd, "provider language", "add-docker add-deploy", "")
	bindAnswers(composeCmd, "count", "", "name source image ports env-count env deps volumes restart add-health health-cmd")
	bindAnswers(dockerfileCmd, "language version port work-dir entry-cmd", "multistage", "")
	bindAnswers(dockerignoreCmd, "language extra", "add-custom", "")
	bindAnswers(helmCmd, "chart-name description chart-version app-version port replicas", "", "")
	bindAnswers(scaffoldCmd, "app-name namespace image replicas port svc-type host storage-size", "add-ingress add-config-map add-hpa add-pvc add-netpol", "")
	bindAnswers(ingressCmd, "tls-secret name namespace host path service-name service-port ingress-class", "tls-enabled", "")
	bindAnswers(configmapCmd, "name namespace count", "", "key value")
	bindAnswers(secretCmd, "name namespace secret-type count", "", "key value-env")
	bindAnswers(hpaCmd, "name namespace target min max cpu mem", "add-memory", "")
	bindAnswers(cronjobCmd, "name namespace schedule image cmd", "suspend", "")
	bindAnswers(pvcCmd, "name namespace storage-class access-mode size", "", "")
	bindAnswers(statefulsetCmd, "name namespace image replicas port service-name storage-size", "", "")
	bindAnswers(daemonsetCmd, "name namespace image port", "host-net", "")
	bindAnswers(jobCmd, "name namespace image cmd backoff comp parallel", "", "")
	bindAnswers(namespaceCmd, "name labels", "", "")
	bindAnswers(rbacCmd, "name namespace resources verbs", "cluster-wide", "")
	bindAnswers(netpolCmd, "name namespace pod-label ingress-from egress-to port", "", "")
	bindAnswers(kustomizeCmd, "app-name image port replicas", "", "")
	bindAnswers(makefileCmd, "language app-name", "", "")
	bindAnswers(manifestCmd, "app-name image replicas container-port service-type", "", "")

	rootCmd.PersistentFlags().BoolVar(&nonInteractive, "non-interactive", false, "Use flags and defaults instead of asking questions")
	rootCmd.PersistentPreRun = func(_ *cobra.Command, _ []string) { positions = map[string]int{} }
}
