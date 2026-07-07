package argocd

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	Namespace   = "argocd"
	DefaultPort = 12358

	ClusterSecretTemplate = `apiVersion: v1
kind: Secret
metadata:
  name: %s
  namespace: argocd
  labels:
    argocd.argoproj.io/secret-type: cluster
type: Opaque
stringData:
  name: %s
  server: %s
  config: |
    {
      "tlsClientConfig": {
        "insecure": true,
        "caData": "",
        "certData": "",
        "keyData": ""
      }
    }
`
)

type Manager struct {
	mgmtContext string
}

func NewManager(mgmtContext string) *Manager {
	return &Manager{mgmtContext: mgmtContext}
}

func (m *Manager) IsInstalled(ctx context.Context) (bool, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"get", "deployment", "argocd-server", "-n", Namespace)
	err := cmd.Run()
	return err == nil, nil
}

func (m *Manager) Install(ctx context.Context) error {
	installed, _ := m.IsInstalled(ctx)
	if installed {
		fmt.Println("ArgoCD is already installed")
		return nil
	}

	fmt.Println("Installing ArgoCD...")

	nsCmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"create", "namespace", Namespace)
	nsCmd.Run()

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"apply", "--server-side", "-n", Namespace,
		"-f", "https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to install ArgoCD: %w\nOutput: %s", err, string(output))
	}

	fmt.Println("ArgoCD installed successfully")
	return nil
}

func (m *Manager) WaitForReady(ctx context.Context, timeout time.Duration) error {
	fmt.Println("Waiting for ArgoCD to be ready...")

	deadline := time.Now().Add(timeout)
	deployments := []string{"argocd-server", "argocd-repo-server"}

	for time.Now().Before(deadline) {
		allReady := true

		for _, dep := range deployments {
			cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
				"get", "deployment", dep, "-n", Namespace,
				"-o", "jsonpath={.status.readyReplicas}")
			output, err := cmd.Output()
			if err != nil || strings.TrimSpace(string(output)) == "" || strings.TrimSpace(string(output)) == "0" {
				allReady = false
				break
			}
		}

		if allReady {
			cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
				"get", "statefulset", "argocd-application-controller", "-n", Namespace,
				"-o", "jsonpath={.status.readyReplicas}")
			output, err := cmd.Output()
			if err != nil || strings.TrimSpace(string(output)) == "" || strings.TrimSpace(string(output)) == "0" {
				allReady = false
			}
		}

		if allReady {
			fmt.Println("ArgoCD is ready")
			return nil
		}

		time.Sleep(5 * time.Second)
	}

	return fmt.Errorf("timeout waiting for ArgoCD to be ready")
}

func (m *Manager) GetInitialAdminPassword(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"get", "secret", "argocd-initial-admin-secret", "-n", Namespace,
		"-o", "jsonpath={.data.password}")
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get ArgoCD admin password: %w", err)
	}

	decodeCmd := exec.CommandContext(ctx, "base64", "-d")
	decodeCmd.Stdin = strings.NewReader(string(output))
	decoded, err := decodeCmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to decode password: %w", err)
	}

	return strings.TrimSpace(string(decoded)), nil
}

func (m *Manager) RegisterCluster(ctx context.Context, clusterName, serverURL string) error {
	fmt.Printf("Registering cluster '%s' with ArgoCD...\n", clusterName)

	clientCert, err := m.getKubeconfigValue(ctx, clusterName, "users", "user.client-certificate-data")
	if err != nil {
		clientCert = ""
	}

	clientKey, err := m.getKubeconfigValue(ctx, clusterName, "users", "user.client-key-data")
	if err != nil {
		clientKey = ""
	}

	secretName := fmt.Sprintf("cluster-%s", strings.ReplaceAll(clusterName, "_", "-"))

	var configJSON string
	if clientCert != "" && clientKey != "" {
		configJSON = fmt.Sprintf(`{
      "tlsClientConfig": {
        "insecure": true,
        "certData": "%s",
        "keyData": "%s"
      }
    }`, clientCert, clientKey)
	} else {
		configJSON = `{
      "tlsClientConfig": {
        "insecure": true
      }
    }`
	}

	secret := fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata:
  name: %s
  namespace: argocd
  labels:
    argocd.argoproj.io/secret-type: cluster
type: Opaque
stringData:
  name: %s
  server: %s
  config: |
    %s
`, secretName, clusterName, serverURL, configJSON)

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"apply", "--server-side", "--force-conflicts", "-f", "-")
	cmd.Stdin = strings.NewReader(secret)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to register cluster '%s': %w\n%s", clusterName, err, string(output))
	}

	fmt.Printf("Cluster '%s' registered successfully\n", clusterName)
	return nil
}

func (m *Manager) getKubeconfigValue(ctx context.Context, contextName, itemType, jsonPath string) (string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "config", "view", "--raw",
		"-o", fmt.Sprintf("jsonpath={.%s[?(@.name==\"%s\")].%s}", itemType, contextName, jsonPath))
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func (m *Manager) Uninstall(ctx context.Context) error {
	fmt.Println("Uninstalling ArgoCD...")

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"delete", "namespace", Namespace, "--ignore-not-found")

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to uninstall ArgoCD: %w", err)
	}

	fmt.Println("ArgoCD uninstalled successfully")
	return nil
}
