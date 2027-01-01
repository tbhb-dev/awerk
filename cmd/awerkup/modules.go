// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/awerkup"
	"go.tbhb.dev/awerk/internal/platform/cli"
)

func registerModules(
	root *cobra.Command,
	process cli.Process,
) (*cli.OutputFlags, func() bool, error) {
	mod, err := awerkup.New(awerkup.Deps{
		Process: process, List: "", Root: nil, Transport: nil, Verifier: nil, Limit: 0,
	})
	if err != nil {
		return nil, nil, err
	}

	return mod.RegisterCLI(root), mod.Expired, nil
}
