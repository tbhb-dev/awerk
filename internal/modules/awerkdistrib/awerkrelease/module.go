// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkrelease connects the awerk-release commands with the release list signer.
package awerkrelease

import (
	"io/fs"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/adapters/releaselist"
	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/list"
	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/list/publish"
	listrenew "go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/list/renew"
	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/root"
	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/root/create"
	rootrenew "go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/cli/awerkrelease/root/renew"
	"go.tbhb.dev/awerk/internal/platform/cli"
)

// Deps supplies the process for awerk-release.
type Deps struct {
	Process cli.Process
}

// Module holds the wired command options for one invocation of awerk-release.
type Module struct {
	list list.Options
	root root.Options
}

// New prepares the awerk-release commands without reading keys or files.
func New(deps Deps) (*Module, error) {
	process := deps.Process
	signer := releaselist.Signer{Now: time.Now}
	pipe := isPipe(process.Stdout)

	return &Module{
		list: list.Options{
			Publish: publish.Options{
				Dir: "", Root: "", Release: "",
				Stdout: process.Stdout, Stderr: process.Stderr, Getenv: process.Getenv,
				Run: func(opts publish.Options) error { return runPublish(signer, opts) },
			},
			Renew: listrenew.Options{
				Dir: "", Root: "", PreviousRoot: "",
				Stdout: process.Stdout, Stderr: process.Stderr, Getenv: process.Getenv,
				Run: func(opts listrenew.Options) error { return runRenew(signer, opts) },
			},
		},
		root: root.Options{
			Create: create.Options{
				Root: "", Stdout: process.Stdout, Pipe: pipe,
				Run: func(opts create.Options) error { return runCreate(signer, opts) },
			},
			Renew: rootrenew.Options{
				Root: "", ReplaceOnlineKey: false, Pipe: pipe,
				Stdout: process.Stdout, Getenv: process.Getenv,
				Run: func(opts rootrenew.Options) error { return runRenewRoot(signer, opts) },
			},
		},
	}, nil
}

// RegisterCLI adds the list and root namespaces to the program.
func (m *Module) RegisterCLI(cmd *cobra.Command) {
	cmd.AddCommand(
		list.NewCmdList(m.list),
		root.NewCmdRoot(m.root),
	)
}

// isPipe reports whether out is a named pipe. A pipe leaves no copy of private keys
// behind, unlike a file or a terminal, and /dev/null and a closed output would lose them.
func isPipe(out any) bool {
	file, ok := out.(interface{ Stat() (fs.FileInfo, error) })
	if !ok {
		return false
	}

	info, err := file.Stat()

	return err == nil && info != nil && info.Mode()&fs.ModeNamedPipe != 0
}
