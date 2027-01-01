// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkworker runs the worker's authenticated session and readiness reports.
package awerkworker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/adapters/workerapi"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/adapters/workeridentity"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/adapters/workerkey"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/adapters/workerrecord"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/app"
	"go.tbhb.dev/awerk/internal/platform/atomicfile"
	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/files"
	"go.tbhb.dev/awerk/internal/platform/privatefolder"
)

const (
	reportEvery = 10 * time.Second
	maxJoinText = 64 << 10
)

// KeyStore is the system's secret store, as used for a worker's lasting key.
type KeyStore = workerkey.Store

// Deps are what the worker program provides.
type Deps struct {
	State     string
	Version   string
	Log       *slog.Logger
	Keys      KeyStore
	KeyInFile bool
	// Ready reports whether the process is polling for work. Nil reports NotPolling.
	Ready func() bool
}

// Module coordinates the worker in its private state directory.
type Module struct{ deps Deps }

// New validates the worker's configuration without opening its state or a connection.
func New(deps Deps) (*Module, error) {
	if !filepath.IsAbs(deps.State) || deps.Version == "" || deps.Log == nil || deps.Keys == nil {
		return nil, errors.New("a worker needs an absolute state directory, version, log, and key store")
	}
	return &Module{deps: deps}, nil
}

func (m *Module) open(ctx context.Context) (app.Membership, func() error, error) {
	var none app.Membership
	if err := privatefolder.Prepare(ctx, m.deps.Log, m.deps.State, "worker"); err != nil {
		return none, nil, err
	}
	path := filepath.Join(m.deps.State, "worker.lock")
	if err := atomicfile.Create(path); err != nil {
		return none, nil, err
	}
	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil {
		return none, nil, fmt.Errorf("lock worker state: %w", err)
	}

	folder := workerrecord.Folder{Path: m.deps.State}
	key := workerkey.New(folder, m.deps.Keys)
	if m.deps.KeyInFile {
		key.InWorkerFolder()
	}
	return workerapi.Membership(folder, key), lock.Unlock, nil
}

// Join enrolls a named worker against the authenticated server in the join string.
func (m *Module) Join(ctx context.Context, name string, token workers.CredentialToken) (workers.WorkerServer, error) {
	membership, release, err := m.open(ctx)
	if err != nil {
		return workers.WorkerServer{}, err
	}
	defer func() { _ = release() }()
	joined, err := app.NewJoiner(membership).Join(ctx, token, app.Applicant{
		Name: name, Version: m.deps.Version, OS: runtime.GOOS, Architecture: runtime.GOARCH,
	})
	if err != nil {
		return workers.WorkerServer{}, err
	}
	return workers.WorkerServer{Address: joined.Address, TrustDomain: joined.TrustDomain, WorkerID: joined.WorkerID}, nil
}

// Leave forgets local membership. Removing the worker from the server is a
// separate management operation.
func (m *Module) Leave(ctx context.Context) error {
	membership, release, err := m.open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = release() }()
	return app.NewJoiner(membership).Leave(ctx, false)
}

// Run keeps a joined worker's certificates current and reports until ctx ends.
func (m *Module) Run(ctx context.Context) error {
	membership, release, err := m.open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = release() }()
	session, err := app.NewSession(membership, m.deps.Log)
	if err != nil {
		return err
	}
	client, err := workerapi.SessionClient(session)
	if err != nil {
		return err
	}
	run, err := workeridentity.Open(ctx, m.deps.State)
	if err != nil {
		return err
	}

	reportCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- session.Run(reportCtx)
		cancel()
	}()

	ticker := time.NewTicker(reportEvery)
	defer ticker.Stop()
	capacity := workers.WorkerResources{CPUs: runtime.NumCPU()}
	for sequence := 1; reportCtx.Err() == nil; sequence++ {
		reason := workers.NotPolling
		if m.deps.Ready != nil && m.deps.Ready() {
			reason = ""
		}
		err := workerapi.Report(reportCtx, client, workers.Report{
			Version: m.deps.Version, OS: runtime.GOOS, Architecture: runtime.GOARCH,
			Run: run, Sequence: sequence, Capacity: capacity, Allocatable: capacity,
			NotReadyReason: reason,
		})
		if errors.Is(err, workers.ErrRemoved) || errors.Is(err, workers.ErrRunSuperseded) {
			cancel()
			<-done
			return err
		}
		if err != nil && reportCtx.Err() == nil {
			m.deps.Log.WarnContext(reportCtx, "could not report worker readiness")
		}

		select {
		case <-reportCtx.Done():
		case <-ticker.C:
		}
	}
	return <-done
}

// RegisterCLI adds the worker's join, leave and run commands.
func RegisterCLI(root *cobra.Command, process cli.Process, keys KeyStore) {
	var state string
	if process.LookupEnv != nil {
		state = process.Getenv("AWERK_WORKER_STATE")
	}
	inFile := false
	command := func(use, short string, args cobra.PositionalArgs, run func(*cobra.Command, *Module, []string) error) *cobra.Command {
		cmd := &cobra.Command{Use: use, Short: short, Args: cli.WrapArgs(args)}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			log := slog.New(slog.NewTextHandler(process.Stderr, nil))
			module, err := New(Deps{State: state, Version: process.Version, Log: log, Keys: keys, KeyInFile: inFile})
			if err != nil {
				return err
			}
			return run(cmd, module, args)
		}
		return cmd
	}

	root.PersistentFlags().StringVar(&state, "state", state, "Absolute worker state directory")
	root.PersistentFlags().BoolVar(&inFile, "key-in-file", false, "Keep the lasting key in the private state directory")
	root.AddCommand(
		command("join NAME", "Join a server with a string supplied on standard input", cobra.ExactArgs(1),
			func(cmd *cobra.Command, m *Module, args []string) error {
				token, err := io.ReadAll(io.LimitReader(process.Stdin, maxJoinText+1))
				if err != nil {
					return fmt.Errorf("read the join string: %w", err)
				}
				if len(token) > maxJoinText {
					return workers.ErrInvalidJoinString
				}
				joined, err := m.Join(cmd.Context(), args[0], workers.NewCredentialToken(strings.TrimSpace(string(token))))
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(process.Stdout, joined.WorkerID)
				return err
			}),
		command("leave", "Forget the server this worker joined", cobra.NoArgs,
			func(cmd *cobra.Command, m *Module, _ []string) error { return m.Leave(cmd.Context()) }),
		command("run", "Run the joined worker session and report readiness", cobra.NoArgs,
			func(cmd *cobra.Command, m *Module, _ []string) error { return m.Run(cmd.Context()) }),
	)
}
