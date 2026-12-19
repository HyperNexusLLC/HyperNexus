package cmd

import (
	"fmt"
	"gitlab.com/HyperNexusLLC/HyperNexus/tui"
	"github.com/spf13/cobra"
	"os"
)

var rootCmd = &cobra.Command{
	Use:   "hypernexus",
	Short: "The ultimate AI CLI assistant, assimilated by HyperNexus",
	Long:  `HyperNexus is an AI pair programmer and terminal assistant: a Go kernel with an MCP tool surface, persistent memory, a web dashboard, and multi-agent orchestration.`,
	Run: func(cmd *cobra.Command, args []string) {
		tui.StartREPL()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
