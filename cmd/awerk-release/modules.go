// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/awerkrelease"
	"go.tbhb.dev/awerk/internal/platform/cli"
)

func registerModules(root *cobra.Command, process cli.Process) error {
	mod, err := awerkrelease.New(awerkrelease.Deps{Process: process})
	if err != nil {
		return err
	}

	mod.RegisterCLI(root)

	return nil
}
