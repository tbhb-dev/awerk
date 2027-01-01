// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command awerkup installs and updates awerk.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/awerk/internal/platform/cli"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	run := prepareRun(cli.Current(version))
	code := run(ctx)

	stop()
	os.Exit(code)
}
