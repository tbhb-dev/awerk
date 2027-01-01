// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"errors"

	"github.com/spf13/cobra"

	secrets "go.tbhb.dev/awerk/internal/modules/secrets/awerk"
	"go.tbhb.dev/awerk/internal/platform/cli"
)

func registerSecrets(root *cobra.Command, process cli.Process) error {
	module, err := secrets.New(secrets.Deps{
		Process: process,
		Socket:  localSocket(process),
	})
	if err != nil {
		return err
	}

	module.RegisterCLI(root)

	return nil
}

func localSocket(process cli.Process) func() (string, error) {
	return func() (string, error) {
		if process.LookupEnv != nil {
			if path := process.Getenv("AWERK_SERVER_SOCKET"); path != "" {
				return path, nil
			}
		}
		return "", errors.New("set AWERK_SERVER_SOCKET to the local server's socket")
	}
}
