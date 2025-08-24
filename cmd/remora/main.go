package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "remora",
		Short: "Remora - Container build tool for game modpacks",
		Long:  "Remora is a CLI tool for building container images from game modpack manifests.",
	}

	// Add build command
	rootCmd.AddCommand(BuildCommand())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
