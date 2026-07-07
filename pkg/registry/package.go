package registry

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type ChartMetadata struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

type PackageResult struct {
	ChartPath   string
	ChartName   string
	Version     string
	PackagePath string
	OCIRef      string
}

func (m *Manager) CreateLocalPackage(ctx context.Context, serviceName, localPath string) (*PackageResult, error) {
	absPath, err := filepath.Abs(localPath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	if err := m.validateHelmChart(absPath); err != nil {
		return nil, fmt.Errorf("invalid helm chart: %w", err)
	}

	metadata, err := m.extractChartMetadata(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract chart metadata: %w", err)
	}

	version := m.generateVersion()

	tempDir, err := os.MkdirTemp("", "helm-package")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}

	packagePath, err := m.packageChart(ctx, absPath, tempDir, version)
	if err != nil {
		os.RemoveAll(tempDir)
		return nil, fmt.Errorf("failed to package chart: %w", err)
	}

	chartName := metadata.Name
	if serviceName != "" {
		chartName = serviceName
	}

	return &PackageResult{
		ChartPath:   absPath,
		ChartName:   chartName,
		Version:     version,
		PackagePath: packagePath,
		OCIRef:      fmt.Sprintf("oci://%s/%s", m.GetLocalURL(), chartName),
	}, nil
}

func (m *Manager) validateHelmChart(chartPath string) error {
	chartYaml := filepath.Join(chartPath, "Chart.yaml")
	if _, err := os.Stat(chartYaml); os.IsNotExist(err) {
		return fmt.Errorf("Chart.yaml not found in %s", chartPath)
	}

	templatesDir := filepath.Join(chartPath, "templates")
	if _, err := os.Stat(templatesDir); os.IsNotExist(err) {
		return fmt.Errorf("templates directory not found in %s", chartPath)
	}

	return nil
}

func (m *Manager) extractChartMetadata(chartPath string) (*ChartMetadata, error) {
	chartYaml := filepath.Join(chartPath, "Chart.yaml")
	data, err := os.ReadFile(chartYaml)
	if err != nil {
		return nil, err
	}

	var metadata ChartMetadata
	if err := yaml.Unmarshal(data, &metadata); err != nil {
		return nil, err
	}

	if metadata.Name == "" {
		return nil, fmt.Errorf("chart name not found in Chart.yaml")
	}

	return &metadata, nil
}

func (m *Manager) generateVersion() string {
	timestamp := time.Now().Format("060102150405")
	return fmt.Sprintf("0.1.0-git-%s", timestamp)
}

func (m *Manager) packageChart(ctx context.Context, chartPath, destDir, version string) (string, error) {
	cmd := exec.CommandContext(ctx, "helm", "package",
		chartPath,
		"-d", destDir,
		"--version", version)

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("helm package failed: %w\n%s", err, string(output))
	}

	outputStr := strings.TrimSpace(string(output))
	parts := strings.Split(outputStr, ": ")
	if len(parts) >= 2 {
		return strings.TrimSpace(parts[len(parts)-1]), nil
	}

	entries, err := os.ReadDir(destDir)
	if err != nil {
		return "", err
	}

	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tgz") {
			return filepath.Join(destDir, entry.Name()), nil
		}
	}

	return "", fmt.Errorf("packaged chart not found")
}

func (m *Manager) PushChart(ctx context.Context, packagePath, ociRef string) error {
	fmt.Printf("Pushing chart to %s...\n", ociRef)

	if err := m.helmLogin(ctx); err != nil {
		fmt.Printf("Warning: helm login failed (may already be logged in): %v\n", err)
	}

	cmd := exec.CommandContext(ctx, "helm", "push",
		packagePath,
		ociRef,
		"--plain-http")

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("helm push failed: %w\n%s", err, string(output))
	}

	fmt.Println("Chart pushed successfully")
	return nil
}

func (m *Manager) helmLogin(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "helm", "registry", "login",
		m.GetLocalURL(),
		"--username", DefaultUser,
		"--password", DefaultPassword,
		"--insecure")

	return cmd.Run()
}

func (m *Manager) PackageAndPush(ctx context.Context, serviceName, localPath string) (*PackageResult, error) {
	if err := m.EnsurePortForward(ctx); err != nil {
		return nil, fmt.Errorf("failed to ensure port-forward: %w", err)
	}

	result, err := m.CreateLocalPackage(ctx, serviceName, localPath)
	if err != nil {
		return nil, err
	}

	defer os.RemoveAll(filepath.Dir(result.PackagePath))

	if err := m.PushChart(ctx, result.PackagePath, result.OCIRef); err != nil {
		return nil, err
	}

	return result, nil
}

func (m *Manager) GetOCIReference(serviceName string) string {
	return fmt.Sprintf("oci://%s/%s", m.GetLocalURL(), serviceName)
}

func (m *Manager) GetClusterOCIReference(serviceName string) string {
	return fmt.Sprintf("oci://%s/%s", m.GetClusterURL(), serviceName)
}
