// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list groups the awerk-release list commands.
package list

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/list/publish"
	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/list/renew"
	"go.tbhb.dev/awerk/internal/platform/cli"
)

// Options supplies the dependencies of the list commands.
type Options struct {
	Publish publish.Options
	Renew   renew.Options
}

// NewCmdList constructs the list command group.
func NewCmdList(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "Publish and renew the signed release list"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.AddCommand(
		publish.NewCmdPublish(opts.Publish),
		renew.NewCmdRenew(opts.Renew),
	)

	return cmd
}
