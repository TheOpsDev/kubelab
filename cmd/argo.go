package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/argocd"
	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/portforward"
	"github.com/TheOpsDev/kubelab/pkg/vcluster"
	"github.com/spf13/cobra"
)

var (
	argoPort   int
	background bool
	stopPF     bool
	showPass   bool
)

var argoCmd = &cobra.Command{
	Use:   "argo",
	Short: "Manage ArgoCD access",
	Long:  `Start port-forwarding to ArgoCD UI or show credentials.`,
	RunE:  runArgo,
}

func init() {
	argoCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	argoCmd.Flags().IntVarP(&argoPort, "port", "p", portforward.DefaultArgoPort, "Local port for ArgoCD UI")
	argoCmd.Flags().BoolVarP(&background, "background", "b", false, "Run port-forward in background")
	argoCmd.Flags().BoolVar(&stopPF, "stop", false, "Stop background port-forward")
	argoCmd.Flags().BoolVar(&showPass, "password", false, "Show ArgoCD admin password")
	rootCmd.AddCommand(argoCmd)
}

func runArgo(cmd *cobra.Command, args []string) error {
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

	vclusterMgr := vcluster.NewManager(kindMgr.GetKubeContext())
	mgmtContext, err := vclusterMgr.Connect(ctx, vcluster.MgmtClusterName, vcluster.MgmtNamespace)
	if err != nil {
		return fmt.Errorf("failed to connect to management vcluster: %w", err)
	}

	if stopPF {
		pfMgr := portforward.NewManager(mgmtContext, argocd.Namespace, "argocd-server", argoPort)
		if err := pfMgr.Stop(); err != nil {
			return fmt.Errorf("failed to stop port-forward: %w", err)
		}
		fmt.Println("Port-forward stopped")
		return nil
	}

	if showPass {
		argoMgr := argocd.NewManager(mgmtContext)
		password, err := argoMgr.GetInitialAdminPassword(ctx)
		if err != nil {
			return fmt.Errorf("failed to get ArgoCD password: %w", err)
		}
		fmt.Println("ArgoCD Credentials:")
		fmt.Println("  Username: admin")
		fmt.Printf("  Password: %s\n", password)
		return nil
	}

	pfMgr := portforward.NewManager(mgmtContext, argocd.Namespace, "argocd-server", argoPort)
	return pfMgr.Start(ctx, background)
}
