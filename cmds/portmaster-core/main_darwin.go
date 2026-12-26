package main

import (
	"github.com/spf13/cobra"

	"github.com/safing/portmaster/cmds/cmdbase"
)

// runPlatformSpecifics runs platform-specific commands before starting the
// service. macOS has no extra commands. Note that packet interception is not
// available on this platform yet - the core service runs the SPN and related
// modules, but does not filter traffic.
func runPlatformSpecifics(cmd *cobra.Command, args []string) {
	if printVersion {
		runFlagCmd(cmdbase.Version, cmd, args)
	}
}
