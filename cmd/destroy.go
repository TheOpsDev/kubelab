package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/portforward"
	"github.com/spf13/cobra"
)

var destroyCmd = &cobra.Command{
	Use:   "destroy",
	Short: "Tear down the local development environment",
	Long:  `Destroys the kind cluster and all associated vclusters.`,
	RunE:  runDestroy,
}

func init() {
	destroyCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	rootCmd.AddCommand(destroyCmd)
}

func runDestroy(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	fmt.Println("🗑️  Destroying kubelab local development environment...")
	fmt.Println()

	pfMgr := portforward.NewManager("", "", "", 0)
	if err := pfMgr.Stop(); err != nil {
		fmt.Printf("Warning: failed to stop port-forward: %v\n", err)
	}

	kindMgr := kind.NewManager(clusterName)
	if err := kindMgr.Delete(ctx); err != nil {
		return fmt.Errorf("failed to delete kind cluster: %w", err)
	}

	fmt.Println()
	fmt.Println("✅ Environment destroyed successfully!")

	return nil
}
