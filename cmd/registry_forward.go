package cmd

import (
	"context"
	"fmt"

	"github.com/TheOpsDev/kubelab/pkg/kind"
	"github.com/TheOpsDev/kubelab/pkg/registry"
	"github.com/spf13/cobra"
)

var (
	registryBackground bool
	registryStop       bool
	registryPort       int
)

var registryForwardCmd = &cobra.Command{
	Use:   "forward",
	Short: "Start port-forwarding to OCI registry",
	Long:  `Starts port-forwarding from localhost to the OCI registry in the cluster.`,
	RunE:  runRegistryForward,
}

func init() {
	registryForwardCmd.Flags().StringVarP(&clusterName, "name", "n", kind.DefaultClusterName, "Name of the kind cluster")
	registryForwardCmd.Flags().BoolVarP(&registryBackground, "background", "b", false, "Run in background")
	registryForwardCmd.Flags().BoolVar(&registryStop, "stop", false, "Stop background port-forward")
	registryForwardCmd.Flags().IntVarP(&registryPort, "port", "p", registry.DefaultPort, "Local port for registry")
	registryCmd.AddCommand(registryForwardCmd)
}

func runRegistryForward(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	kindMgr := kind.NewManager(clusterName)
	exists, err := kindMgr.ClusterExists()
	if err != nil {
		return fmt.Errorf("failed to check kind cluster: %w", err)
	}
	if !exists {
		return fmt.Errorf("kind cluster '%s' does not exist. Run 'kubelab setup' first", clusterName)
	}

	regMgr := registry.NewManager(kindMgr.GetKubeContext(), registryPort)

	if registryStop {
		return regMgr.StopPortForward()
	}

	deployed, _ := regMgr.IsDeployed(ctx)
	if !deployed {
		return fmt.Errorf("OCI registry not deployed. Run 'kubelab registry deploy' first")
	}

	return regMgr.StartPortForward(ctx, registryBackground)
}
