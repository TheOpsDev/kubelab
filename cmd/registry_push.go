package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"github.com/spf13/cobra"
)

var (
	chartServiceName string
)

var registryPushCmd = &cobra.Command{
	Use:   "push <chart-path>",
	Short: "Package and push a local Helm chart",
	Long: `Packages a local Helm chart and pushes it to the local OCI registry.

The chart will be versioned with format: 0.1.0-git-{YYMMDDHHmmss}

Example:
  kubelab registry push ./charts/my-app
  kubelab registry push ./charts/my-app --service my-service`,
	Args: cobra.ExactArgs(1),
	RunE: runRegistryPush,
}

func init() {
	registryPushCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	registryPushCmd.Flags().StringVarP(&chartServiceName, "service", "s", "", "Service name for OCI reference (defaults to chart name)")
	registryCmd.AddCommand(registryPushCmd)
}

func runRegistryPush(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	chartPath := args[0]

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}
	if !exists {
		return fmt.Errorf("kind cluster '%s' does not exist. Run 'kubelab setup' first", clusterName)
	}

	regMgr := registry.NewManager(kindMgr.GetKubeContext(), registry.DefaultPort)

	deployed, _ := regMgr.IsDeployed(ctx)
	if !deployed {
		return fmt.Errorf("OCI registry not deployed. Run 'kubelab registry deploy' first")
	}

	result, err := regMgr.PackageAndPush(ctx, chartServiceName, chartPath)
	if err != nil {
		return fmt.Errorf("failed to package and push chart: %w", err)
	}

	fmt.Println()
	fmt.Println("📦 Chart Published:")
	fmt.Printf("   Name:    %s\n", result.ChartName)
	fmt.Printf("   Version: %s\n", result.Version)
	fmt.Printf("   OCI Ref: %s:%s\n", result.OCIRef, result.Version)
	fmt.Println()
	fmt.Println("To use in kubelab.yaml:")
	fmt.Printf("   - name: %s\n", result.ChartName)
	fmt.Printf("     repo: oci://%s\n", regMgr.GetClusterURL())
	fmt.Printf("     chart: %s\n", result.ChartName)
	fmt.Printf("     version: \"%s\"\n", result.Version)

	return nil
}
