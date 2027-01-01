// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command awerk-worker runs the awerk worker.
package main

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	secretsworker "go.tbhb.dev/awerk/internal/modules/secrets/awerkworker"
	workersworker "go.tbhb.dev/awerk/internal/modules/workers/awerkworker"
	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/signals"
	"go.tbhb.dev/awerk/internal/platform/program"
)

var version = "dev"

const (
	exitSIGINT  = 130 // 128 + SIGINT
	exitSIGTERM = 143 // 128 + SIGTERM
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	interrupts, stopSignals := signals.Driver{}.Interrupts()

	// The first signal starts a clean shutdown. A second signal exits at once.
	go func() {
		<-interrupts
		cancel()

		sig := <-interrupts
		if sig == signals.Terminate {
			os.Exit(exitSIGTERM)
		}

		os.Exit(exitSIGINT)
	}()

	code := run(ctx, cli.Current(version))

	stopSignals()
	cancel()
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
	root.Use = "awerk-worker"
	root.Short = "Manage the awerk worker session"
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
	workersworker.RegisterCLI(root, process, secretsworker.New())

	return cli.Exit(root.ExecuteContext(ctx), process.Stderr, cli.OutputMode{})
}
