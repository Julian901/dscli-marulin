package main

import (
	"context"
	"fmt"
	"github.com/Julian901/dscli-marulin/internal/lp"
	"github.com/Julian901/dscli-marulin/internal/outfmt"
	"github.com/Julian901/dscli-marulin/internal/version"
	"github.com/spf13/cobra"
	"os"
)

var rootCmd = &cobra.Command{
	Use: "dscli", Short: "DeepSeek webchat · Marulin modification (no API)", Version: version.Version,
	RunE: func(cmd *cobra.Command, _ []string) error { return interactive(cmd.Context()) },
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		org, _ := cmd.Flags().GetBool("org")
		color, _ := cmd.Flags().GetBool("no-color")
		verbose, _ := cmd.Flags().GetBool("verbose")
		outfmt.SetOutputWriter(cmd.OutOrStdout())
		outfmt.SetColorEnabled(!color)
		outfmt.SetVerbose(verbose)
		lp.SetDiagnostics(verbose)
		if org {
			outfmt.SetOutputMode("org")
		} else {
			outfmt.SetOutputMode("markdown")
		}
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().Bool("org", false, "Org output")
	rootCmd.PersistentFlags().Bool("no-color", false, "Disable colors")
	rootCmd.PersistentFlags().Bool("verbose", false, "Debug output")
	rootCmd.AddCommand(&cobra.Command{Use: "migrate", Hidden: true, RunE: func(*cobra.Command, []string) error { return lp.ImportPythonChats() }})
	rootCmd.AddCommand(&cobra.Command{Use: "login", Short: "Open DeepSeek for manual sign-in", RunE: func(cmd *cobra.Command, _ []string) error { return loginBrowser(cmd.Context()) }})
}
func AddRootCommand(cmd *cobra.Command) *cobra.Command { rootCmd.AddCommand(cmd); return cmd }
func RootExecute() error                               { return rootCmd.Execute() }
func main() {
	ctx, cancel := signalContext(context.Background())
	defer cancel()
	rootCmd.SetContext(ctx)
	if err := RootExecute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
