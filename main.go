package main

import (
	"os"

	"github.com/TheOpsDev/kubelab/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
