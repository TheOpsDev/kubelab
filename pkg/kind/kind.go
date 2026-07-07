package kind

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	DefaultClusterName = "kubelab"
	KindConfigTemplate = `kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: %s
nodes:
  - role: control-plane
    labels:
      ingress-ready: "true"
    extraPortMappings:
      - containerPort: 80
        hostPort: 80
        protocol: TCP
      - containerPort: 443
        hostPort: 443
        protocol: TCP
  - role: worker
  - role: worker
networking:
  podSubnet: "10.244.0.0/16"
  serviceSubnet: "10.96.0.0/12"
`
)

type Manager struct {
	clusterName string
}

func NewManager(clusterName string) *Manager {
	if clusterName == "" {
		clusterName = DefaultClusterName
	}
	return &Manager{clusterName: clusterName}
}

func (m *Manager) ClusterName() string {
	return m.clusterName
}

func (m *Manager) ClusterExists() (bool, error) {
	cmd := exec.Command("kind", "get", "clusters")
	output, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("failed to get kind clusters: %w", err)
	}

	clusters := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, cluster := range clusters {
		if strings.TrimSpace(cluster) == m.clusterName {
			return true, nil
		}
	}
	return false, nil
}

func (m *Manager) Create(ctx context.Context) error {
	exists, err := m.ClusterExists()
	if err != nil {
		return err
	}
	if exists {
		fmt.Printf("Kind cluster '%s' already exists\n", m.clusterName)
		return nil
	}

	fmt.Printf("Creating kind cluster '%s'...\n", m.clusterName)

	config := fmt.Sprintf(KindConfigTemplate, m.clusterName)
	cmd := exec.CommandContext(ctx, "kind", "create", "cluster", "--config", "-")
	cmd.Stdin = strings.NewReader(config)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to create kind cluster: %w\n%s", err, string(output))
	}

	fmt.Printf("Kind cluster '%s' created successfully\n", m.clusterName)
	return nil
}

func (m *Manager) Delete(ctx context.Context) error {
	exists, err := m.ClusterExists()
	if err != nil {
		return err
	}
	if !exists {
		fmt.Printf("Kind cluster '%s' does not exist\n", m.clusterName)
		return nil
	}

	fmt.Printf("Deleting kind cluster '%s'...\n", m.clusterName)
	cmd := exec.CommandContext(ctx, "kind", "delete", "cluster", "--name", m.clusterName)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to delete kind cluster: %w", err)
	}

	fmt.Printf("Kind cluster '%s' deleted successfully\n", m.clusterName)
	return nil
}

func (m *Manager) WaitForReady(ctx context.Context, timeout time.Duration) error {
	fmt.Println("Waiting for kind cluster to be ready...")

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		cmd := exec.CommandContext(ctx, "kubectl", "cluster-info", "--context", fmt.Sprintf("kind-%s", m.clusterName))
		if err := cmd.Run(); err == nil {
			fmt.Println("Kind cluster is ready")
			return nil
		}
		time.Sleep(2 * time.Second)
	}

	return fmt.Errorf("timeout waiting for kind cluster to be ready")
}

func (m *Manager) GetKubeContext() string {
	return fmt.Sprintf("kind-%s", m.clusterName)
}
