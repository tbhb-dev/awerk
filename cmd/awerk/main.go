// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command awerk manages workflows, workers, and secrets.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	workerscli "go.tbhb.dev/awerk/internal/modules/workers/awerk"
	workflowcli "go.tbhb.dev/awerk/internal/modules/workflows/awerk"
	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/signals"
	"go.tbhb.dev/awerk/internal/platform/program"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	hangup, stopHangup, _ := signals.Driver{}.Hangup(ctx)
	code := run(hangup, cli.Current(version))

	stopHangup()
	stop()
	os.Exit(code)
}

func run(ctx context.Context, process cli.Process) int {
	if process.Version == "" {
		process.Version = "dev"
	}
	if err := program.Hold(process.Version); err != nil {
		return cli.Exit(err, process.Stderr, cli.OutputMode{})
	}

	root := new(cobra.Command)
	root.Use = "awerk"
	root.Short = "Manage awerk workflows, workers, and secrets"
	root.Version = process.Version
	root.SetVersionTemplate("{{.Version}}\n")
	root.SilenceErrors = true
	root.SilenceUsage = true
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetArgs(process.Args)
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.AddCommand(cli.NewCmdVersion(root.Name(), process, nil))
	workflowcli.RegisterCLI(root, process)
	if err := registerSecrets(root, process); err != nil {
		return cli.Exit(err, process.Stderr, cli.OutputMode{})
	}

	workers, err := workerscli.New(workerscli.Deps{Process: process, Socket: localSocket(process)})
	if err != nil {
		return cli.Exit(err, process.Stderr, cli.OutputMode{})
	}
	workers.RegisterCLI(root)

	return cli.Exit(root.ExecuteContext(ctx), process.Stderr, cli.OutputMode{})
}
