package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/apps"
	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/vcluster"
	"github.com/spf13/cobra"
)

var appsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List deployed applications",
	Long:  `Lists all applications deployed through ArgoCD.`,
	RunE:  runAppsList,
}

func init() {
	appsListCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	appsCmd.AddCommand(appsListCmd)
}

func runAppsList(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}
	if !exists {
		return fmt.Errorf("kind cluster '%s' does not exist. Run 'kubelab setup' first", clusterName)
	}

	vclusterMgr := vcluster.NewManager(kindMgr.GetKubeContext())
	mgmtContext, err := vclusterMgr.Connect(ctx, vcluster.MgmtClusterName, vcluster.MgmtNamespace)
	if err != nil {
		return fmt.Errorf("failed to connect to management vcluster: %w", err)
	}

	appsMgr := apps.NewManager(mgmtContext)

	appNames, err := appsMgr.List(ctx)
	if err != nil {
		return fmt.Errorf("failed to list applications: %w", err)
	}

	if len(appNames) == 0 {
		fmt.Println("No applications deployed")
		fmt.Println()
		fmt.Println("To deploy applications, create an kubelab.yaml config file and run:")
		fmt.Println("  kubelab apps apply")
		return nil
	}

	fmt.Println("📦 Deployed Applications:")
	fmt.Println()
	fmt.Printf("%-25s %-15s %-15s\n", "NAME", "HEALTH", "SYNC")
	fmt.Println("─────────────────────────────────────────────────────")

	for _, name := range appNames {
		health, sync, err := appsMgr.GetStatus(ctx, name)
		if err != nil {
			health = "Unknown"
			sync = "Unknown"
		}

		healthIcon := getHealthIcon(health)
		syncIcon := getSyncIcon(sync)

		fmt.Printf("%-25s %s %-13s %s %-13s\n", name, healthIcon, health, syncIcon, sync)
	}

	fmt.Println()
	return nil
}

func getHealthIcon(health string) string {
	switch health {
	case "Healthy":
		return "✅"
	case "Progressing":
		return "🔄"
	case "Degraded":
		return "❌"
	case "Suspended":
		return "⏸️"
	default:
		return "❓"
	}
}

func getSyncIcon(sync string) string {
	switch sync {
	case "Synced":
		return "✅"
	case "OutOfSync":
		return "🔄"
	default:
		return "❓"
	}
}
