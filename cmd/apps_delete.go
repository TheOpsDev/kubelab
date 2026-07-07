package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/apps"
	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/vcluster"
	"github.com/spf13/cobra"
)

var appsDeleteCmd = &cobra.Command{
	Use:   "delete [app-name]",
	Short: "Delete an application",
	Long:  `Deletes an application from ArgoCD.`,
	Args:  cobra.ExactArgs(1),
	RunE:  runAppsDelete,
}

func init() {
	appsDeleteCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	appsCmd.AddCommand(appsDeleteCmd)
}

func runAppsDelete(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	appToDelete := args[0]

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}
	if !exists {
		return fmt.Errorf("kind cluster '%s' does not exist", clusterName)
	}

	vclusterMgr := vcluster.NewManager(kindMgr.GetKubeContext())
	mgmtContext, err := vclusterMgr.Connect(ctx, vcluster.MgmtClusterName, vcluster.MgmtNamespace)
	if err != nil {
		return fmt.Errorf("failed to connect to management vcluster: %w", err)
	}

	appsMgr := apps.NewManager(mgmtContext)

	fmt.Printf("Deleting application '%s'...\n", appToDelete)
	if err := appsMgr.Delete(ctx, appToDelete); err != nil {
		return fmt.Errorf("failed to delete application: %w", err)
	}

	fmt.Printf("✅ Application '%s' deleted\n", appToDelete)
	return nil
}
