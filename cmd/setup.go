package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/TheOpsDev/kubelab/pkg/argocd"
	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"github.com/TheOpsDev/kubelab/pkg/vcluster"
	"github.com/spf13/cobra"
)

var (
	clusterName string
	skipArgo    bool
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Create the local development environment",
	Long: `Creates a complete local Kubernetes development environment:
  - Kind cluster as the host
  - Management vcluster with ArgoCD
  - Workload vcluster for application deployments`,
	RunE: runSetup,
}

func init() {
	setupCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	setupCmd.Flags().BoolVar(&skipArgo, "skip-argocd", false, "Skip ArgoCD installation")
	rootCmd.AddCommand(setupCmd)
}

func runSetup(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	fmt.Println("🚀 Setting up kubelab local development environment...")
	fmt.Println()

	kindMgr := kind.NewManager(clusterName)
	if err := kindMgr.Create(ctx); err != nil {
		return fmt.Errorf("failed to create kind cluster: %w", err)
	}

	if err := kindMgr.WaitForReady(ctx, 2*time.Minute); err != nil {
		return fmt.Errorf("kind cluster not ready: %w", err)
	}
	fmt.Println()

	vclusterMgr := vcluster.NewManager(kindMgr.GetKubeContext())

	fmt.Println("📦 Creating virtual clusters...")
	if err := vclusterMgr.Create(ctx, vcluster.MgmtClusterName, vcluster.MgmtNamespace); err != nil {
		return fmt.Errorf("failed to create management vcluster: %w", err)
	}

	if err := vclusterMgr.WaitForReady(ctx, vcluster.MgmtClusterName, vcluster.MgmtNamespace, 5*time.Minute); err != nil {
		return fmt.Errorf("management vcluster not ready: %w", err)
	}

	if err := vclusterMgr.Create(ctx, vcluster.WorkloadClusterName, vcluster.WorkloadNamespace); err != nil {
		return fmt.Errorf("failed to create workload vcluster: %w", err)
	}

	if err := vclusterMgr.WaitForReady(ctx, vcluster.WorkloadClusterName, vcluster.WorkloadNamespace, 5*time.Minute); err != nil {
		return fmt.Errorf("workload vcluster not ready: %w", err)
	}
	fmt.Println()

	mgmtContext, err := vclusterMgr.Connect(ctx, vcluster.MgmtClusterName, vcluster.MgmtNamespace)
	if err != nil {
		return fmt.Errorf("failed to connect to management vcluster: %w", err)
	}

	workloadContext, err := vclusterMgr.Connect(ctx, vcluster.WorkloadClusterName, vcluster.WorkloadNamespace)
	if err != nil {
		return fmt.Errorf("failed to connect to workload vcluster: %w", err)
	}

	fmt.Println("📦 Deploying OCI Registry...")
	regMgr := registry.NewManager(kindMgr.GetKubeContext(), registry.DefaultPort)
	if err := regMgr.Deploy(ctx); err != nil {
		fmt.Printf("Warning: failed to deploy OCI registry: %v\n", err)
	} else {
		if err := regMgr.StartPortForward(ctx, true); err != nil {
			fmt.Printf("Warning: failed to start registry port-forward: %v\n", err)
		}
	}
	fmt.Println()

	if !skipArgo {
		fmt.Println("🔧 Installing ArgoCD...")
		argoMgr := argocd.NewManager(mgmtContext)

		if err := argoMgr.Install(ctx); err != nil {
			return fmt.Errorf("failed to install ArgoCD: %w", err)
		}

		if err := argoMgr.WaitForReady(ctx, 8*time.Minute); err != nil {
			return fmt.Errorf("ArgoCD not ready: %w", err)
		}

		workloadServerURL := fmt.Sprintf("https://%s.%s.svc:443", vcluster.WorkloadClusterName, vcluster.WorkloadNamespace)
		if err := argoMgr.RegisterCluster(ctx, workloadContext, workloadServerURL); err != nil {
			fmt.Printf("Warning: failed to register workload cluster: %v\n", err)
		}

		password, err := argoMgr.GetInitialAdminPassword(ctx)
		if err != nil {
			fmt.Printf("Warning: could not retrieve ArgoCD password: %v\n", err)
		} else {
			fmt.Println()
			fmt.Println("📋 ArgoCD Credentials:")
			fmt.Println("   Username: admin")
			fmt.Printf("   Password: %s\n", password)
		}
	}

	fmt.Println()
	fmt.Println("📦 OCI Registry Details:")
	fmt.Printf("   Local URL:   oci://%s\n", regMgr.GetLocalURL())
	fmt.Printf("   Cluster URL: oci://%s\n", regMgr.GetClusterURL())
	fmt.Printf("   Username:    %s\n", registry.DefaultUser)
	fmt.Printf("   Password:    %s\n", registry.DefaultPassword)

	fmt.Println()
	fmt.Println("✅ Setup complete!")
	fmt.Println()
	fmt.Println("Available commands:")
	fmt.Println("  kubelab list    - Show available vclusters")
	fmt.Println("  kubelab argo    - Start port-forwarding to ArgoCD UI")
	fmt.Println("  kubelab apps    - Manage applications")
	fmt.Println("  kubelab registry - Manage OCI registry")
	fmt.Println("  kubelab destroy - Tear down the environment")

	return nil
}
