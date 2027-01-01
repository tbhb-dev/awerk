// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkdev assembles the development tool commands.
package awerkdev

import (
	"context"
	"fmt"
	"io"

	"go.tbhb.dev/awerk/internal/modules/awerkdev/internal/cli/awerkdev/gen-api"
	"go.tbhb.dev/awerk/internal/modules/awerkdev/internal/cli/awerkdev/gen-faults"
	"go.tbhb.dev/awerk/internal/modules/awerkdev/internal/cli/awerkdev/lint-packages"
	"go.tbhb.dev/awerk/internal/modules/awerkdev/internal/cli/awerkdev/scan-vulns"
)

const usage = `Usage: awerk-dev <command> [arguments]

Commands:
  gen-api        Generate or verify API definitions and format Go bindings
  gen-faults     Generate Go declarations for fault pages
  lint-packages  Select Bazel packages to lint for a Git change
  scan-vulns     Check dependency lockfiles with osv-scanner
`

// Run dispatches a development command and returns its exit status.
func Run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, usage)

		return 2
	}

	switch args[0] {
	case "-h", "--help", "help":
		_, _ = io.WriteString(stdout, usage)

		return 0
	case "gen-api":
		return genapi.NewCmd(stderr)(ctx, args[1:])
	case "gen-faults":
		return genfaults.NewCmd(stderr)(ctx, args[1:])
	case "lint-packages":
		return lintpackages.NewCmd(getenv, stdout, stderr)(ctx, args[1:])
	case "scan-vulns":
		return scanvulns.NewCmd(stdout, stderr)(ctx, args[1:])
	default:
		_, _ = fmt.Fprintf(stderr, "awerk-dev: unknown command %q\n%s", args[0], usage)

		return 2
	}
}
