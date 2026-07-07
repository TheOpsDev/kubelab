package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/vcluster"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "Show available vclusters",
	Long:  `Lists all vclusters in the kubelab environment.`,
	RunE:  runList,
}

func init() {
	listCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	rootCmd.AddCommand(listCmd)
}

func runList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}

	if !exists {
		fmt.Printf("Kind cluster '%s' does not exist\n", clusterName)
		fmt.Println("Run 'kubelab setup' to create the environment")
		return nil
	}

	fmt.Printf("📦 Virtual Clusters in '%s':\n", clusterName)
	fmt.Println()

	vclusterMgr := vcluster.NewManager(kindMgr.GetKubeContext())
	output, err := vclusterMgr.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list vclusters: %w", err)
	}

	fmt.Println(output)

	return nil
}
