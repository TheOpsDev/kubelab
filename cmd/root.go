package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "kubelab",
	Short: "Virtual cluster management tool for local Kubernetes development",
	Long: `kubelab is a CLI tool that automates the setup of a local Kubernetes
development environment using Kind and vcluster.

It creates:
  - A Kind cluster as the host
  - Two virtual clusters (mgmt-cluster and workload-cluster)
  - ArgoCD in the management cluster for GitOps deployments`,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.CompletionOptions.DisableDefaultCmd = true
}

func exitWithError(msg string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s: %v\n", msg, err)
	} else {
		fmt.Fprintf(os.Stderr, "Error: %s\n", msg)
	}
	os.Exit(1)
}
