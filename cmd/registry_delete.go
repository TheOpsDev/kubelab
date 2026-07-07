package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"github.com/spf13/cobra"
)

var registryDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete local OCI registry",
	Long:  `Deletes the OCI registry from the cluster and stops port-forwarding.`,
	RunE:  runRegistryDelete,
}

func init() {
	registryDeleteCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	registryCmd.AddCommand(registryDeleteCmd)
}

func runRegistryDelete(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}
	if !exists {
		fmt.Println("Kind cluster does not exist, nothing to delete")
		return nil
	}

	regMgr := registry.NewManager(kindMgr.GetKubeContext(), registry.DefaultPort)

	if err := regMgr.StopPortForward(); err != nil {
		fmt.Printf("Warning: failed to stop port-forward: %v\n", err)
	}

	return regMgr.Delete(ctx)
}
