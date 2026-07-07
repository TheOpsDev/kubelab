package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const DefaultConfigFile = "kubelab.yaml"

type Config struct {
	Clusters map[string][]AppConfig `yaml:"clusters"`
}

type AppConfig struct {
	Name            string         `yaml:"name"`
	Repo            string         `yaml:"repo,omitempty"`
	Chart           string         `yaml:"chart,omitempty"`
	Path            string         `yaml:"path,omitempty"`
	Version         string         `yaml:"version,omitempty"`
	Namespace       string         `yaml:"namespace,omitempty"`
	Values          map[string]any `yaml:"values,omitempty"`
	ValuesFiles     []string       `yaml:"valuesFiles,omitempty"`
	CreateNamespace bool           `yaml:"createNamespace,omitempty"`
}

func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigFile
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve config path: %w", err)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) Validate() error {
	if len(c.Clusters) == 0 {
		return fmt.Errorf("no clusters defined in config")
	}

	for clusterName, apps := range c.Clusters {
		for i, app := range apps {
			if app.Name == "" {
				return fmt.Errorf("app at index %d in cluster '%s' has no name", i, clusterName)
			}
			if app.Repo == "" && app.Path == "" {
				return fmt.Errorf("app '%s' in cluster '%s' must have either 'repo' or 'path'", app.Name, clusterName)
			}
			if app.Repo != "" && app.Chart == "" {
				return fmt.Errorf("app '%s' in cluster '%s' has 'repo' but no 'chart'", app.Name, clusterName)
			}
		}
	}

	return nil
}

func (c *Config) GetAppsForCluster(clusterName string) []AppConfig {
	return c.Clusters[clusterName]
}

func (c *Config) GetAllClusterNames() []string {
	names := make([]string, 0, len(c.Clusters))
	for name := range c.Clusters {
		names = append(names, name)
	}
	return names
}
