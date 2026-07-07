package cmd

import (
	"github.com/spf13/cobra"
)

var registryCmd = &cobra.Command{
	Use:   "registry",
	Short: "Manage local OCI registry",
	Long:  `Commands for managing the local OCI registry for Helm chart development.`,
}

func init() {
	rootCmd.AddCommand(registryCmd)
}
