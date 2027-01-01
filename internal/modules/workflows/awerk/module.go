// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerk registers the workflow commands.
package awerk

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/workflows/internal/cli/awerk/workflows"
	"go.tbhb.dev/awerk/internal/platform/cli"
)

func RegisterCLI(root *cobra.Command, process cli.Process) {
	root.AddCommand(workflows.New(process))
}
