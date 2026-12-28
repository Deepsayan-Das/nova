/*
Copyright © 2026 Deepsayan-Das <deepsayandas274@gmail.com>
*/
package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/AlecAivazis/survey/v2"
	"github.com/spf13/cobra"
)

// scaffoldCmd generates a complete Kubernetes application stack in one shot
var scaffoldCmd = &cobra.Command{
	Use:   "scaffold",
	Short: "Generate a complete Kubernetes application stack",
	Long: `scaffold creates a full set of Kubernetes manifests for a production-ready
application in a single command. It generates:
  - Namespace
  - Deployment
  - Service (ClusterIP/NodePort/LoadBalancer)
  - Ingress (optional)
  - ConfigMap (optional)
  - HPA (optional)
  - PersistentVolumeClaim (optional)
  - NetworkPolicy (optional)

All files are written to ./k8s/<app-name>/ for clean organization.`,
	RunE: runScaffold,
}

func runScaffold(cmd *cobra.Command, args []string) error {
	// Core config
	var appName, namespace, image, replicasStr, portStr, svcType string
	if err := ask(cmd, "app-name", &survey.Input{Message: "Application name:", Default: "my-app"}, &appName); err != nil {
		return err
	}
	if err := ask(cmd, "namespace", &survey.Input{Message: "Namespace:", Default: appName}, &namespace); err != nil {
		return err
	}
	if err := ask(cmd, "image", &survey.Input{Message: "Container image:", Default: "nginx:latest"}, &image); err != nil {
		return err
	}
	if err := ask(cmd, "replicas", &survey.Input{Message: "Replica count:", Default: "2"}, &replicasStr); err != nil {
		return err
	}
	if err := ask(cmd, "port", &survey.Input{Message: "Container port:", Default: "8080"}, &portStr); err != nil {
		return err
	}
	if err := ask(cmd, "svc-type", &survey.Select{
		Message: "Service type:",
		Options: []string{"ClusterIP", "NodePort", "LoadBalancer"},
		Default: "ClusterIP",
	}, &svcType); err != nil {
		return err
	}

	appName = strings.TrimSpace(appName)
	namespace = strings.TrimSpace(namespace)
	image = strings.TrimSpace(image)
	replicas, _ := strconv.Atoi(strings.TrimSpace(replicasStr))
	port, _ := strconv.Atoi(strings.TrimSpace(portStr))

	// Optional components
	var addIngress, addConfigMap, addHPA, addPVC, addNetPol bool
	if err := ask(cmd, "add-ingress", &survey.Confirm{Message: "Generate Ingress?", Default: true}, &addIngress); err != nil {
		return err
	}
	if err := ask(cmd, "add-config-map", &survey.Confirm{Message: "Generate ConfigMap?", Default: true}, &addConfigMap); err != nil {
		return err
	}
	if err := ask(cmd, "add-hpa", &survey.Confirm{Message: "Generate HPA (autoscaling)?", Default: true}, &addHPA); err != nil {
		return err
	}
	if err := ask(cmd, "add-pvc", &survey.Confirm{Message: "Generate PersistentVolumeClaim?", Default: false}, &addPVC); err != nil {
		return err
	}
	if err := ask(cmd, "add-netpol", &survey.Confirm{Message: "Generate NetworkPolicy?", Default: false}, &addNetPol); err != nil {
		return err
	}

	// Output directory
	k8sDir := filepath.Join("k8s", appName)
	if err := os.MkdirAll(k8sDir, 0755); err != nil {
		return fmt.Errorf("creating directory %s: %w", k8sDir, err)
	}

	generated := 0

	// 1. Namespace
	nsContent := GenerateNamespace(namespace, map[string]string{"app": appName})
	if err := writeScaffoldFile(k8sDir, "namespace.yaml", nsContent); err != nil {
		return err
	}
	generated++

	// 2. Deployment
	depCfg := K8sConfig{
		AppName:       appName,
		Image:         image,
		Replicas:      replicas,
		ContainerPort: port,
	}
	depContent := GenerateK8sDeployment(depCfg)
	if err := writeScaffoldFile(k8sDir, "deployment.yaml", depContent); err != nil {
		return err
	}
	generated++

	// 3. Service
	svcCfg := K8sConfig{
		AppName:       appName,
		Image:         image,
		ContainerPort: port,
		ServiceType:   svcType,
	}
	svcContent := GenerateK8sService(svcCfg)
	if err := writeScaffoldFile(k8sDir, "service.yaml", svcContent); err != nil {
		return err
	}
	generated++

	// 4. Ingress
	if addIngress {
		var host string
		if err := ask(cmd, "host", &survey.Input{Message: "Ingress hostname:", Default: appName + ".example.com"}, &host); err != nil {
			return err
		}

		ingCfg := IngressConfig{
			Name:         appName + "-ingress",
			Namespace:    namespace,
			Host:         strings.TrimSpace(host),
			Path:         "/",
			ServiceName:  appName + "-service",
			ServicePort:  port,
			IngressClass: "nginx",
		}
		if err := writeScaffoldFile(k8sDir, "ingress.yaml", GenerateIngress(ingCfg)); err != nil {
			return err
		}
		generated++
	}

	// 5. ConfigMap
	if addConfigMap {
		cmCfg := ConfigMapConfig{
			Name:      appName + "-config",
			Namespace: namespace,
			Data: map[string]string{
				"APP_NAME":  appName,
				"APP_ENV":   "production",
				"LOG_LEVEL": "info",
			},
		}
		if err := writeScaffoldFile(k8sDir, "configmap.yaml", GenerateConfigMap(cmCfg)); err != nil {
			return err
		}
		generated++
	}

	// 6. HPA
	if addHPA {
		hpaCfg := HPAConfig{
			Name:             appName + "-hpa",
			Namespace:        namespace,
			TargetDeployment: appName + "-deployment",
			MinReplicas:      replicas,
			MaxReplicas:      replicas * 5,
			CPUPercent:       70,
		}
		if err := writeScaffoldFile(k8sDir, "hpa.yaml", GenerateHPA(hpaCfg)); err != nil {
			return err
		}
		generated++
	}

	// 7. PVC
	if addPVC {
		var storageSize string
		if err := ask(cmd, "storage-size", &survey.Input{Message: "PVC storage size:", Default: "5Gi"}, &storageSize); err != nil {
			return err
		}

		pvcCfg := PVCConfig{
			Name:       appName + "-pvc",
			Namespace:  namespace,
			AccessMode: "ReadWriteOnce",
			Size:       strings.TrimSpace(storageSize),
		}
		if err := writeScaffoldFile(k8sDir, "pvc.yaml", GeneratePVC(pvcCfg)); err != nil {
			return err
		}
		generated++
	}

	// 8. NetworkPolicy
	if addNetPol {
		npCfg := NetworkPolicyConfig{
			Name:        appName + "-netpol",
			Namespace:   namespace,
			PodLabel:    appName,
			IngressFrom: "same-namespace",
			EgressTo:    "all",
			Port:        port,
		}
		if err := writeScaffoldFile(k8sDir, "networkpolicy.yaml", GenerateNetworkPolicy(npCfg)); err != nil {
			return err
		}
		generated++
	}

	fmt.Printf("\n✓ Generated %d Kubernetes manifests in %s/\n", generated, filepath.ToSlash(k8sDir))
	fmt.Printf("  Apply with: kubectl apply -f %s/\n", filepath.ToSlash(k8sDir))
	return nil
}

func writeScaffoldFile(dir, filename, content string) error {
	outPath := filepath.Join(dir, filename)
	if err := os.WriteFile(outPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("writing %s: %w", outPath, err)
	}
	fmt.Printf("  ✓ %s\n", filepath.ToSlash(outPath))
	return nil
}

func init() {
	clusterCmd.AddCommand(scaffoldCmd)
}
