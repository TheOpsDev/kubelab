package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/apps"
	"github.com/TheOpsDev/kubelab/pkg/config"
	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"github.com/TheOpsDev/kubelab/pkg/vcluster"
	"github.com/spf13/cobra"
)

var (
	configFile    string
	targetCluster string
	appName       string
)

var appsApplyCmd = &cobra.Command{
	Use:   "apply",
	Short: "Apply applications from config file",
	Long: `Reads the kubelab.yaml config file and deploys applications
to the specified clusters via ArgoCD.`,
	RunE: runAppsApply,
}

func init() {
	appsApplyCmd.Flags().StringVarP(&configFile, "config", "c", config.DefaultConfigFile, "Path to config file")
	appsApplyCmd.Flags().StringVarP(&targetCluster, "cluster", "", "", "Only deploy to specific cluster")
	appsApplyCmd.Flags().StringVarP(&appName, "app", "a", "", "Only deploy specific application")
	appsApplyCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	appsCmd.AddCommand(appsApplyCmd)
}

func runAppsApply(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	cfg, err := config.Load(configFile)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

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

	workloadContext, err := vclusterMgr.Connect(ctx, vcluster.WorkloadClusterName, vcluster.WorkloadNamespace)
	if err != nil {
		fmt.Printf("Warning: failed to connect to workload vcluster: %v\n", err)
	} else {
		workloadServerURL := fmt.Sprintf("https://%s.%s.svc:443", vcluster.WorkloadClusterName, vcluster.WorkloadNamespace)
		appsMgr.SetClusterInfo("workload-cluster", workloadContext, workloadServerURL)
	}

	regMgr := registry.NewManager(kindMgr.GetKubeContext(), registry.DefaultPort)
	if deployed, _ := regMgr.IsDeployed(ctx); deployed {
		appsMgr.SetRegistryManager(regMgr)
	}

	fmt.Println("📦 Applying applications from config...")
	fmt.Println()

	clustersToProcess := cfg.GetAllClusterNames()
	if targetCluster != "" {
		clustersToProcess = []string{targetCluster}
	}

	totalApplied := 0
	for _, cluster := range clustersToProcess {
		clusterApps := cfg.GetAppsForCluster(cluster)
		if len(clusterApps) == 0 {
			continue
		}

		fmt.Printf("Cluster: %s\n", cluster)
		for _, appCfg := range clusterApps {
			if appName != "" && appCfg.Name != appName {
				continue
			}

			argoApp, err := appsMgr.BuildApplication(ctx, appCfg, cluster)
			if err != nil {
				fmt.Printf("  ❌ %s: failed to build application: %v\n", appCfg.Name, err)
				continue
			}

			if err := appsMgr.Apply(ctx, argoApp); err != nil {
				fmt.Printf("  ❌ %s: failed to apply: %v\n", appCfg.Name, err)
				continue
			}

			fmt.Printf("  ✅ %s applied\n", appCfg.Name)
			totalApplied++
		}
		fmt.Println()
	}

	fmt.Printf("Applied %d application(s)\n", totalApplied)
	return nil
}
