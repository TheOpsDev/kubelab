package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"github.com/spf13/cobra"
)

var registryDeployCmd = &cobra.Command{
	Use:   "deploy",
	Short: "Deploy local OCI registry",
	Long:  `Deploys a Zot-based OCI registry in the Kind cluster for local Helm chart development.`,
	RunE:  runRegistryDeploy,
}

func init() {
	registryDeployCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	registryCmd.AddCommand(registryDeployCmd)
}

func runRegistryDeploy(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}
	if !exists {
		return fmt.Errorf("kind cluster '%s' does not exist. Run 'kubelab setup' first", clusterName)
	}

	regMgr := registry.NewManager(kindMgr.GetKubeContext(), registry.DefaultPort)

	if err := regMgr.Deploy(ctx); err != nil {
		return fmt.Errorf("failed to deploy registry: %w", err)
	}

	if err := regMgr.StartPortForward(ctx, true); err != nil {
		fmt.Printf("Warning: failed to start port-forward: %v\n", err)
		fmt.Println("Run 'kubelab registry forward' to start port-forwarding manually")
	}

	fmt.Println()
	fmt.Println("📦 OCI Registry Details:")
	fmt.Printf("   Local URL:   oci://%s\n", regMgr.GetLocalURL())
	fmt.Printf("   Cluster URL: oci://%s\n", regMgr.GetClusterURL())
	fmt.Printf("   Username:    %s\n", registry.DefaultUser)
	fmt.Printf("   Password:    %s\n", registry.DefaultPassword)

	return nil
}
