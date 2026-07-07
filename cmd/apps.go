package cmd

import (
	"github.com/spf13/cobra"
)

var appsCmd = &cobra.Command{
	Use:   "apps",
	Short: "Manage applications deployed through ArgoCD",
	Long:  `Commands for managing Helm charts and applications deployed via ArgoCD.`,
}

func init() {
	rootCmd.AddCommand(appsCmd)
}
