package apps

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/TheOpsDev/kubelab/pkg/config"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"gopkg.in/yaml.v3"
)

const (
	ArgoNamespace = "argocd"
)

type ClusterInfo struct {
	Context   string
	ServerURL string
}

type Manager struct {
	mgmtContext string
	clusterMap  map[string]ClusterInfo
	registryMgr *registry.Manager
}

func NewManager(mgmtContext string) *Manager {
	return &Manager{
		mgmtContext: mgmtContext,
		clusterMap:  make(map[string]ClusterInfo),
	}
}

func (m *Manager) SetClusterInfo(clusterName, context, serverURL string) {
	m.clusterMap[clusterName] = ClusterInfo{
		Context:   context,
		ServerURL: serverURL,
	}
}

func (m *Manager) SetRegistryManager(regMgr *registry.Manager) {
	m.registryMgr = regMgr
}

type ArgoApplication struct {
	APIVersion string              `yaml:"apiVersion"`
	Kind       string              `yaml:"kind"`
	Metadata   ArgoMetadata        `yaml:"metadata"`
	Spec       ArgoApplicationSpec `yaml:"spec"`
}

type ArgoMetadata struct {
	Name      string `yaml:"name"`
	Namespace string `yaml:"namespace"`
}

type ArgoApplicationSpec struct {
	Project     string          `yaml:"project"`
	Source      ArgoSource      `yaml:"source"`
	Destination ArgoDestination `yaml:"destination"`
	SyncPolicy  *ArgoSyncPolicy `yaml:"syncPolicy,omitempty"`
}

type ArgoSource struct {
	RepoURL        string    `yaml:"repoURL"`
	Chart          string    `yaml:"chart,omitempty"`
	Path           string    `yaml:"path,omitempty"`
	TargetRevision string    `yaml:"targetRevision,omitempty"`
	Helm           *ArgoHelm `yaml:"helm,omitempty"`
}

type ArgoHelm struct {
	Values     string   `yaml:"values,omitempty"`
	ValueFiles []string `yaml:"valueFiles,omitempty"`
}

type ArgoDestination struct {
	Server    string `yaml:"server,omitempty"`
	Name      string `yaml:"name,omitempty"`
	Namespace string `yaml:"namespace"`
}

type ArgoSyncPolicy struct {
	Automated   *ArgoAutomated `yaml:"automated,omitempty"`
	SyncOptions []string       `yaml:"syncOptions,omitempty"`
}

type ArgoAutomated struct {
	Prune    bool `yaml:"prune"`
	SelfHeal bool `yaml:"selfHeal"`
}

func (m *Manager) BuildApplication(ctx context.Context, app config.AppConfig, clusterName string) (*ArgoApplication, error) {
	argoApp := &ArgoApplication{
		APIVersion: "argoproj.io/v1alpha1",
		Kind:       "Application",
		Metadata: ArgoMetadata{
			Name:      app.Name,
			Namespace: ArgoNamespace,
		},
		Spec: ArgoApplicationSpec{
			Project: "default",
			Destination: ArgoDestination{
				Namespace: app.Namespace,
			},
			SyncPolicy: &ArgoSyncPolicy{
				Automated: &ArgoAutomated{
					Prune:    true,
					SelfHeal: true,
				},
				SyncOptions: []string{},
			},
		},
	}

	if app.Namespace == "" {
		argoApp.Spec.Destination.Namespace = "default"
	}

	if app.CreateNamespace {
		argoApp.Spec.SyncPolicy.SyncOptions = append(argoApp.Spec.SyncPolicy.SyncOptions, "CreateNamespace=true")
	}

	if clusterName == "mgmt-cluster" {
		argoApp.Spec.Destination.Server = "https://kubernetes.default.svc"
	} else {
		clusterInfo, ok := m.clusterMap[clusterName]
		if ok && clusterInfo.ServerURL != "" {
			argoApp.Spec.Destination.Server = clusterInfo.ServerURL
		} else if ok && clusterInfo.Context != "" {
			argoApp.Spec.Destination.Name = clusterInfo.Context
		} else {
			argoApp.Spec.Destination.Name = clusterName
		}
	}

	if app.Path != "" {
		if m.registryMgr != nil {
			result, err := m.registryMgr.PackageAndPush(ctx, app.Name, app.Path)
			if err != nil {
				return nil, fmt.Errorf("failed to package local chart: %w", err)
			}
			argoApp.Spec.Source = ArgoSource{
				RepoURL:        fmt.Sprintf("%s/%s", m.registryMgr.GetClusterURL(), result.ChartName),
				Chart:          result.ChartName,
				TargetRevision: result.Version,
			}
		} else {
			return nil, fmt.Errorf("local path specified but no registry configured. Run 'kubelab registry deploy' first")
		}
	} else {
		argoApp.Spec.Source = ArgoSource{
			RepoURL:        app.Repo,
			Chart:          app.Chart,
			TargetRevision: app.Version,
		}
		if app.Version == "" {
			argoApp.Spec.Source.TargetRevision = "*"
		}
	}

	if len(app.Values) > 0 {
		valuesYaml, err := yaml.Marshal(app.Values)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal values: %w", err)
		}
		argoApp.Spec.Source.Helm = &ArgoHelm{
			Values: string(valuesYaml),
		}
	}

	if len(app.ValuesFiles) > 0 {
		if argoApp.Spec.Source.Helm == nil {
			argoApp.Spec.Source.Helm = &ArgoHelm{}
		}
		argoApp.Spec.Source.Helm.ValueFiles = app.ValuesFiles
	}

	return argoApp, nil
}

func (m *Manager) Apply(ctx context.Context, app *ArgoApplication) error {
	manifest, err := yaml.Marshal(app)
	if err != nil {
		return fmt.Errorf("failed to marshal application: %w", err)
	}

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"apply", "--server-side", "--force-conflicts", "-f", "-")
	cmd.Stdin = strings.NewReader(string(manifest))

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to apply application: %w\n%s", err, string(output))
	}

	return nil
}

func (m *Manager) Delete(ctx context.Context, appName string) error {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"delete", "application", appName, "-n", ArgoNamespace, "--ignore-not-found")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to delete application: %w\n%s", err, string(output))
	}

	return nil
}

func (m *Manager) List(ctx context.Context) ([]string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"get", "applications", "-n", ArgoNamespace,
		"-o", "jsonpath={.items[*].metadata.name}")

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list applications: %w", err)
	}

	names := strings.Fields(string(output))
	return names, nil
}

func (m *Manager) GetStatus(ctx context.Context, appName string) (string, string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.mgmtContext,
		"get", "application", appName, "-n", ArgoNamespace,
		"-o", "jsonpath={.status.health.status},{.status.sync.status}")

	output, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("failed to get application status: %w", err)
	}

	parts := strings.Split(string(output), ",")
	health := ""
	sync := ""
	if len(parts) >= 1 {
		health = parts[0]
	}
	if len(parts) >= 2 {
		sync = parts[1]
	}

	return health, sync, nil
}
