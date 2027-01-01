// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/awerk/internal/platform/database/sqlite"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/awerk/sdk/go"
	"go.tbhb.dev/awerk/sdk/go/common"
	api "go.tbhb.dev/awerk/sdk/go/secrets"
)

func TestPrivateSocket(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("this fixture uses a Unix filesystem socket directory")
	}

	// Keep the path below the kernel's Unix socket address limit.
	folder, err := os.MkdirTemp("/tmp", "awerk-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(folder)

	settings := privateConfig{
		socket: filepath.Join(folder, "server.sock"), keyFile: filepath.Join(folder, "test.key"),
		workerOrigin: "https://worker.example.test",
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if err := os.WriteFile(settings.keyFile, []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(folder, "awerk.db")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	hold, release, err := settings.acquire(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	// A database originally opened without a socket has the same migrations.
	db, err := sqlite.Open(ctx, path, (privateConfig{}).migrations()...)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	server, module, err := settings.start(ctx, db, hold, log)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(2 * time.Second):
			t.Error("private listener didn't shut down")
		}
	}()

	names, err := module.ForIdentity().ListServerKeys(ctx)
	if err != nil || len(names) == 0 {
		t.Fatalf("identity didn't initialize its keys: %v, %v", names, err)
	}

	client, err := sdk.New(sdk.Config{
		Socket: settings.socket, CheckPeer: func(conn *net.UnixConn) error { return sockets.CheckPeer(conn) },
	})
	if err != nil {
		t.Fatal(err)
	}

	secretsAPI, err := api.NewClientWithResponses(client.URL(), api.WithHTTPClient(client))
	if err != nil {
		t.Fatal(err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, client.URL()+"/api/v1/workers", nil)
	if err != nil {
		t.Fatal(err)
	}
	workers, err := client.Do(request)
	if err != nil {
		t.Fatalf("list workers through the local socket: %v", err)
	}
	_ = workers.Body.Close()

	data := common.HiddenJSON(`{"token":"ghp_synthetic-only"}`)
	created, err := secretsAPI.CreateSecretWithResponse(ctx, nil, api.CreateSecretJSONRequestBody{
		Name: "test-token", Type: "github-token", Data: &data,
	})
	if err != nil || created.JSON201 == nil {
		t.Fatalf("create through the local socket: %v", err)
	}

	list, err := secretsAPI.ListSecretsWithResponse(ctx)
	if err != nil || list.JSON200 == nil ||
		!slices.Equal(list.JSON200.Secrets, []api.Secret{*created.JSON201}) {
		t.Fatalf("list through the local socket: %v, %v", list, err)
	}
}
