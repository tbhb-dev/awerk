// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	"go.tbhb.dev/awerk/internal/httpapi/system"
	"go.tbhb.dev/awerk/internal/modules/web"
	webserver "go.tbhb.dev/awerk/internal/modules/web/awerkserver"
	workflows "go.tbhb.dev/awerk/internal/modules/workflows/awerkserver"
	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/database/postgres"
	"go.tbhb.dev/awerk/internal/platform/database/sqlite"
	"go.tbhb.dev/awerk/internal/platform/health"
	"go.tbhb.dev/awerk/internal/platform/httpserver"
)

func serveCommand(process cli.Process) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "serve"
	cmd.Short = "Serve the read-only workflow API on loopback"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	port := cmd.Flags().Uint16("port", 8421, "Loopback port (0 selects a free port)")
	webPort := cmd.Flags().Uint16("web-port", 0, "Port for the loopback web UI (0 disables it)")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return serve(cmd.Context(), process, *port, *webPort)
	}

	return cmd
}

func serve(ctx context.Context, process cli.Process, port, webPort uint16) error {
	log := slog.New(slog.NewTextHandler(process.Stderr, nil))
	mux := http.NewServeMux()
	private, err := privateOptions(process)
	if err != nil {
		return err
	}
	var addressDB string
	if process.LookupEnv != nil {
		addressDB = process.Getenv("AWERK_DATABASE")
	}
	if addressDB == "" {
		addressDB = ":memory:"
	}
	open := sqlite.Open
	if strings.HasPrefix(addressDB, "postgres://") || strings.HasPrefix(addressDB, "postgresql://") {
		open = postgres.Open
	}
	hold, release, err := private.acquire(ctx, addressDB)
	if err != nil {
		return err
	}
	defer release()
	migrations := append([]fs.FS{workflows.Migrations()}, private.migrations()...)
	db, err := open(ctx, addressDB, migrations...)
	if err != nil {
		return err
	}
	defer db.Close()
	workflows.RegisterHTTP(mux, log, db.For("workflows"))
	checks := new(health.Checklist)
	checks.Ready("database", db.Connected)
	handler, err := health.Handler(ctx, mux, checks)
	if err != nil {
		return err
	}

	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp4", address)
	if err != nil {
		return err
	}
	defer listener.Close()

	group, service := errgroup.WithContext(ctx)
	service, stop := context.WithCancel(service)
	defer stop()
	privateServer, _, err := private.start(service, db, hold, log)
	if err != nil {
		return err
	}
	if privateServer != nil {
		group.Go(func() error { return privateServer.Run(service) })
	}
	if webPort != 0 {
		ui, err := webListener(service, log, process.Version, checks, webPort)
		if err != nil {
			stop()
			return errors.Join(err, group.Wait())
		}
		group.Go(func() error { return ui.Run(service) })
	}
	group.Go(func() error { return servePublic(service, process, handler, listener) })
	return group.Wait()
}

func webListener(ctx context.Context, log *slog.Logger, version string, checks *health.Checklist, port uint16) (*webserver.Module, error) {
	origin := "http://127.0.0.1:" + strconv.Itoa(int(port))
	ui, err := webserver.New(webserver.Deps{Config: web.Config{Origin: origin, Addresses: []string{"127.0.0.1"}, Port: port}, Log: log, Permits: netip.Addr.IsLoopback})
	if err != nil {
		return nil, err
	}
	ready, err := checks.Readiness(ctx)
	if err != nil {
		return nil, err
	}
	api, err := system.New(system.Deps{Log: log, Ready: ready, Version: version, PID: os.Getpid(), Requests: new(httpserver.Requests)})
	if err != nil {
		return nil, err
	}
	if err := api.RegisterWeb(ui.Routes()); err != nil {
		return nil, err
	}
	return ui, ui.Start(ctx)
}

func servePublic(ctx context.Context, process cli.Process, handler http.Handler, listener net.Listener) error {
	server := health.Server(handler)
	health.CloseUnused(server)

	if _, err := fmt.Fprintln(process.Stdout, "http://"+listener.Addr().String()); err != nil {
		return err
	}

	stopped := make(chan error, 1)
	cancel := context.AfterFunc(ctx, func() {
		shutdown, stop := context.WithTimeout(context.WithoutCancel(ctx), health.Timeout)
		defer stop()

		stopped <- server.Shutdown(shutdown)
	})
	defer cancel()

	err := server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return <-stopped
	}

	return err
}
