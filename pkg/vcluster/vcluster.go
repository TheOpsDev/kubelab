package vcluster

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	MgmtClusterName     = "mgmt-cluster"
	WorkloadClusterName = "workload-cluster"
	MgmtNamespace       = "vcluster-mgmt"
	WorkloadNamespace   = "vcluster-workload"

	VClusterValuesTemplate = `vcluster:
  resources:
    limits:
      cpu: "1"
      memory: "1Gi"
    requests:
      cpu: "100m"
      memory: "256Mi"

syncer:
  extraArgs:
    - --sync-all-nodes
    - --sync-node-changes

sync:
  nodes:
    enabled: true
    syncAllNodes: true
  persistentvolumes:
    enabled: true
  ingresses:
    enabled: true

fallbackHostDns: true

storage:
  persistence: true
  size: 5Gi
`
)

type Manager struct {
	hostContext string
}

func NewManager(hostContext string) *Manager {
	return &Manager{hostContext: hostContext}
}

func (m *Manager) ClusterExists(ctx context.Context, name, namespace string) (bool, error) {
	cmd := exec.CommandContext(ctx, "vcluster", "list", "--output", "json")
	output, err := cmd.Output()
	if err != nil {
		if strings.Contains(string(output), "no vclusters found") {
			return false, nil
		}
		return false, nil
	}

	return strings.Contains(string(output), name), nil
}

func (m *Manager) Create(ctx context.Context, name, namespace string) error {
	exists, _ := m.ClusterExists(ctx, name, namespace)
	if exists {
		fmt.Printf("vcluster '%s' already exists in namespace '%s'\n", name, namespace)
		return nil
	}

	fmt.Printf("Creating vcluster '%s' in namespace '%s'...\n", name, namespace)

	nsCmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext, "create", "namespace", namespace)
	nsCmd.Run()

	valuesFile := fmt.Sprintf("/tmp/vcluster-%s-values.yaml", name)
	values := `sync:
  toHost:
    pods:
      enabled: true
    secrets:
      enabled: true
    configMaps:
      enabled: true
    services:
      enabled: true
    endpoints:
      enabled: true
    persistentVolumeClaims:
      enabled: true
    ingresses:
      enabled: true
  fromHost:
    nodes:
      enabled: true
      selector:
        all: true
networking:
  advanced:
    fallbackHostCluster: true
`
	if err := os.WriteFile(valuesFile, []byte(values), 0644); err != nil {
		return fmt.Errorf("failed to write values file: %w", err)
	}
	defer os.Remove(valuesFile)

	cmd := exec.CommandContext(ctx, "vcluster", "create", name,
		"--namespace", namespace,
		"--context", m.hostContext,
		"--connect=false",
		"--update-current=false",
		"--values", valuesFile,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to create vcluster '%s': %w\n%s", name, err, string(output))
	}

	fmt.Printf("vcluster '%s' created successfully\n", name)
	return nil
}

func (m *Manager) Delete(ctx context.Context, name, namespace string) error {
	fmt.Printf("Deleting vcluster '%s' from namespace '%s'...\n", name, namespace)

	cmd := exec.CommandContext(ctx, "vcluster", "delete", name,
		"--namespace", namespace,
		"--context", m.hostContext,
		"--delete-namespace",
	)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to delete vcluster '%s': %w", name, err)
	}

	fmt.Printf("vcluster '%s' deleted successfully\n", name)
	return nil
}

func (m *Manager) WaitForReady(ctx context.Context, name, namespace string, timeout time.Duration) error {
	fmt.Printf("Waiting for vcluster '%s' to be ready...\n", name)

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
			"get", "pods", "-n", namespace,
			"-l", fmt.Sprintf("app=vcluster,release=%s", name),
			"-o", "jsonpath={.items[0].status.phase}")
		output, err := cmd.Output()
		if err == nil && strings.TrimSpace(string(output)) == "Running" {
			fmt.Printf("vcluster '%s' is ready\n", name)
			return nil
		}
		time.Sleep(5 * time.Second)
	}

	return fmt.Errorf("timeout waiting for vcluster '%s' to be ready", name)
}

func (m *Manager) Connect(ctx context.Context, name, namespace string) (string, error) {
	contextName := fmt.Sprintf("vcluster_%s_%s_%s", name, namespace, m.hostContext)

	dockerName := fmt.Sprintf("vcluster_%s_%s_%s_background_proxy", name, namespace, m.hostContext)
	stopCmd := exec.CommandContext(ctx, "docker", "rm", "-f", dockerName)
	stopCmd.Run()

	cmd := exec.CommandContext(ctx, "vcluster", "connect", name,
		"--namespace", namespace,
		"--context", m.hostContext,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to connect to vcluster '%s': %w\n%s", name, err, string(output))
	}

	time.Sleep(2 * time.Second)

	homeDir, _ := os.UserHomeDir()
	mainKubeconfig := filepath.Join(homeDir, ".kube", "config")
	localKubeconfig := "./kubeconfig.yaml"

	if _, err := os.Stat(localKubeconfig); err == nil {
		mergeCmd := exec.CommandContext(ctx, "kubectl", "config", "view", "--flatten")
		mergeCmd.Env = append(os.Environ(), fmt.Sprintf("KUBECONFIG=%s:%s", mainKubeconfig, localKubeconfig))
		merged, err := mergeCmd.Output()
		if err != nil {
			return "", fmt.Errorf("failed to merge kubeconfig: %w", err)
		}

		if err := os.WriteFile(mainKubeconfig, merged, 0600); err != nil {
			return "", fmt.Errorf("failed to save merged kubeconfig: %w", err)
		}

		os.Remove(localKubeconfig)
	}

	return contextName, nil
}

func (m *Manager) GetKubeconfig(ctx context.Context, name, namespace string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "vcluster", "connect", name,
		"--namespace", namespace,
		"--context", m.hostContext,
		"--print",
	)

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get kubeconfig for vcluster '%s': %w", name, err)
	}

	return output, nil
}

func (m *Manager) GetServerURL(ctx context.Context, contextName string) (string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "config", "view",
		"--context", contextName,
		"-o", "jsonpath={.clusters[?(@.name==\""+contextName+"\")].cluster.server}")

	output, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(output)) == "" {
		cmd = exec.CommandContext(ctx, "kubectl", "config", "view",
			"-o", "jsonpath={.clusters[0].cluster.server}")
		output, err = cmd.Output()
		if err != nil {
			return "", fmt.Errorf("failed to get server URL: %w", err)
		}
	}

	return strings.TrimSpace(string(output)), nil
}

func (m *Manager) List(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "vcluster", "list", "--context", m.hostContext)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to list vclusters: %w", err)
	}
	return string(output), nil
}

type VClusterInfo struct {
	Name       string
	Namespace  string
	Status     string
	Context    string
	AgeMinutes int
}

func (m *Manager) GetClusterInfo(ctx context.Context, name, namespace string) (*VClusterInfo, error) {
	exists, err := m.ClusterExists(ctx, name, namespace)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("vcluster '%s' not found", name)
	}

	return &VClusterInfo{
		Name:      name,
		Namespace: namespace,
		Context:   fmt.Sprintf("vcluster_%s_%s_%s", name, namespace, m.hostContext),
	}, nil
}

