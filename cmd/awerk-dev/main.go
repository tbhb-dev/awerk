// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command awerk-dev runs awerk's development tools.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/awerk/internal/modules/awerkdev/awerkdev"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := awerkdev.Run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(status)
}
