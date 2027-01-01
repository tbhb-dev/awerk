// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"go.tbhb.dev/awerk/internal/modules/identity"
	identityserver "go.tbhb.dev/awerk/internal/modules/identity/awerkserver"
	secrets "go.tbhb.dev/awerk/internal/modules/secrets/awerkserver"
	workers "go.tbhb.dev/awerk/internal/modules/workers/awerkserver"
	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/database"
	"go.tbhb.dev/awerk/internal/platform/database/postgres"
	"go.tbhb.dev/awerk/internal/platform/database/sqlite"
	"go.tbhb.dev/awerk/internal/platform/httpserver"
	"go.tbhb.dev/awerk/internal/platform/ownership"
)

type privateConfig struct {
	socket, keyFile, postgresDirect, workerOrigin string
}

func privateOptions(process cli.Process) (privateConfig, error) {
	if process.LookupEnv == nil {
		return privateConfig{}, nil
	}

	config := privateConfig{
		socket:         process.Getenv("AWERK_SERVER_SOCKET"),
		keyFile:        process.Getenv("AWERK_SECRETS_KEY_FILE"),
		postgresDirect: process.Getenv("AWERK_POSTGRES_DIRECT_URL"),
		workerOrigin:   process.Getenv("AWERK_WORKER_ORIGIN"),
	}
	switch {
	case config.socket == "" && config.keyFile == "" && config.workerOrigin == "":
		return config, nil
	case !filepath.IsAbs(config.socket) || config.keyFile == "":
		return privateConfig{}, errors.New("set AWERK_SERVER_SOCKET to an absolute path and AWERK_SECRETS_KEY_FILE to enable secrets")
	}

	if config.workerOrigin != "" {
		origin, err := url.Parse(config.workerOrigin)
		if err != nil || origin.Scheme != "https" || origin.Hostname() == "" ||
			origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery ||
			origin.Fragment != "" || origin.Opaque != "" {
			return privateConfig{}, errors.New("AWERK_WORKER_ORIGIN must be an HTTPS origin")
		}
	}

	return config, nil
}

func (privateConfig) migrations() []fs.FS {
	return []fs.FS{secrets.Migrations(), identityserver.Migrations(), workers.Migrations()}
}

// acquire takes the database's server lock before opening the database.
func (p privateConfig) acquire(ctx context.Context, address string) (ownership.Hold, func(), error) {
	if p.socket == "" {
		return ownership.Hold{}, func() {}, nil
	}

	var acquired ownership.Acquired
	var path string
	var err error
	switch {
	case strings.HasPrefix(address, "postgres://"), strings.HasPrefix(address, "postgresql://"):
		direct := postgres.Direct{URL: address, DirectURL: p.postgresDirect}
		acquired, path, err = direct.Acquire(ctx)
	default:
		acquired, path, err = sqlite.AcquireFile(ctx, address)
	}
	if err != nil {
		return ownership.Hold{}, func() {}, err
	}

	return ownership.Hold{Lock: acquired.Lock, Path: path, Sole: true}, func() {
		_ = acquired.Release()
	}, nil
}

// start opens a listener that has no routes in common with the public loopback mux.
func (p privateConfig) start(
	ctx context.Context, db *database.DB, hold ownership.Hold, log *slog.Logger,
) (*httpserver.Server, *secrets.Module, error) {
	if p.socket == "" {
		return nil, nil, nil
	}

	deployment, err := db.DeploymentID(ctx)
	if err != nil {
		return nil, nil, err
	}

	module, err := secrets.New(secrets.Deps{
		DB: db.For("secrets"), DeploymentID: deployment, KeyFile: p.keyFile, Hold: hold, Log: log,
	})
	if err != nil {
		return nil, nil, err
	}

	authority, err := identityserver.New(identityserver.Deps{
		Config: identity.DefaultConfig(), DB: db.For("identity"), DeploymentID: db.DeploymentID,
		Keys: module.ForIdentity(), Hold: hold, Log: log,
	})
	if err != nil {
		return nil, nil, err
	}
	if err := authority.Start(ctx); err != nil {
		return nil, nil, err
	}

	mux := http.NewServeMux()
	if err := module.RegisterHTTP(mux); err != nil {
		return nil, nil, err
	}

	if p.workerOrigin != "" {
		management, err := workers.New(workers.Deps{
			DB: db.For("workers"), Log: log, Authority: authority.Issuer(),
			Version: version, WorkerOrigin: p.workerOrigin,
		})
		if err != nil {
			return nil, nil, err
		}
		management.RegisterHTTP(mux)
	}

	server := httpserver.New(log, mux, httpserver.Options{
		Socket: p.socket,
		BodyLimits: map[string]int64{
			"POST /api/v1/secrets": 64 << 10,
		},
	})
	if err := server.Start(ctx); err != nil {
		return nil, nil, err
	}

	return server, module, nil
}
