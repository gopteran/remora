package remora

import (
	"fmt"
	"strings"

	"github.com/gopteran/remora/pkg/containers/docker"
	"github.com/spf13/cobra"
)

func createListCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list [resource]",
		Aliases: []string{"ls"},
		Short:   "List container resources (images, containers)",
		Long: `List available container resources managed by Remora.

Supported resource types:
  images, image, img       List container images
  containers, container    List containers (running by default)

Examples:
  remora list                    # List images (default)
  remora list images             # List all images
  remora list containers         # List running containers
  remora list containers --all   # List all containers (including stopped)
  remora list --quiet            # Show only IDs`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resource := "images" // default
			if len(args) > 0 {
				resource = strings.ToLower(args[0])
			}

			fmt.Printf("📋 Listing %s...\n", resource)

			switch resource {
			case "images", "image", "img":
				return listImages(cmd)
			case "containers", "container", "cont":
				return listContainers(cmd)
			default:
				return fmt.Errorf("unknown resource type: %s\n\nSupported types:\n  • images, image, img\n  • containers, container", resource)
			}
		},
	}

	cmd.Flags().BoolP("all", "a", false, "Show all resources (including stopped containers)")
	cmd.Flags().BoolP("quiet", "q", false, "Only show resource IDs")

	return cmd
}

func listImages(cmd *cobra.Command) error {
	client, err := docker.NewDockerClient()
	if err != nil {
		return fmt.Errorf("failed to create Docker client: %w", err)
	}
	defer client.Close()

	quiet, _ := cmd.Flags().GetBool("quiet")

	images, err := docker.ListImages(client, quiet)
	if err != nil {
		return fmt.Errorf("failed to list images: %w", err)
	}

	if len(images) == 0 {
		fmt.Println("No images found")
		return nil
	}

	if quiet {
		for _, image := range images {
			fmt.Println(image)
		}
	} else {
		fmt.Println("REPOSITORY\t\tTAG\t\tIMAGE ID\t\tCREATED\t\tSIZE")
		for _, image := range images {
			fmt.Println(image)
		}
	}

	return nil
}

func listContainers(cmd *cobra.Command) error {
	client, err := docker.NewDockerClient()
	if err != nil {
		return fmt.Errorf("failed to create Docker client: %w", err)
	}
	defer client.Close()

	all, _ := cmd.Flags().GetBool("all")
	quiet, _ := cmd.Flags().GetBool("quiet")

	containers, err := docker.ListContainers(client, all, quiet)
	if err != nil {
		return fmt.Errorf("failed to list containers: %w", err)
	}

	if len(containers) == 0 {
		if all {
			fmt.Println("No containers found")
		} else {
			fmt.Println("No running containers found")
		}
		return nil
	}

	if quiet {
		for _, container := range containers {
			fmt.Println(container)
		}
	} else {
		fmt.Println("CONTAINER ID\t\tIMAGE\t\tCOMMAND\t\tCREATED\t\tSTATUS\t\tPORTS\t\tNAMES")
		for _, container := range containers {
			fmt.Println(container)
		}
	}

	return nil
}
