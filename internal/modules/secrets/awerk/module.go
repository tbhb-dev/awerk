// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerk adds secret management to the local command line.
package awerk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"

	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/awerk/sdk/go"
	"go.tbhb.dev/awerk/sdk/go/common"
	api "go.tbhb.dev/awerk/sdk/go/secrets"
)

const maxSecretBytes = 32 << 10

var (
	errResponse = errors.New("unexpected secret response")
	errData     = errors.New("secret data must be a JSON object of at most 32 KiB")
)

// Deps supplies the caller's process and a way to find the server's local socket.
type Deps struct {
	Process cli.Process
	Socket  func() (string, error)
}

// Module is the secret command group.
type Module struct{ deps Deps }

// New prepares command wiring without connecting to the server.
func New(deps Deps) (*Module, error) {
	if deps.Socket == nil {
		return nil, errors.New("secret commands need the local server socket")
	}

	return &Module{deps: deps}, nil
}

// RegisterCLI adds list, view, and create to the CLI.
func (m *Module) RegisterCLI(root *cobra.Command) {
	group := new(cobra.Command)
	group.Use, group.Short = "secret", "Manage credentials stored by the local server"
	group.Args = cli.WrapArgs(cli.CommandGroupArgs)
	group.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	group.AddCommand(m.list(), m.view(), m.create())
	root.AddCommand(group)
}

func (m *Module) api() (*api.ClientWithResponses, error) {
	path, err := m.deps.Socket()
	if err != nil {
		return nil, err
	}

	client, err := sdk.New(sdk.Config{
		Socket: path, CheckPeer: func(conn *net.UnixConn) error { return sockets.CheckPeer(conn) },
	})
	if err != nil {
		return nil, err
	}

	return api.NewClientWithResponses(client.URL(), api.WithHTTPClient(client))
}

func (m *Module) list() *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List secret records as JSON"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		client, err := m.api()
		if err != nil {
			return err
		}

		response, err := client.ListSecretsWithResponse(cmd.Context())
		if err != nil {
			return err
		}
		if response.JSON200 == nil {
			return errResponse
		}

		return json.NewEncoder(m.deps.Process.Stdout).Encode(response.JSON200)
	}

	return cmd
}

func (m *Module) view() *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "view ID", "Show one secret record as JSON"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		client, err := m.api()
		if err != nil {
			return err
		}

		response, err := client.GetSecretWithResponse(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if response.JSON200 == nil {
			return errResponse
		}

		return json.NewEncoder(m.deps.Process.Stdout).Encode(response.JSON200)
	}

	return cmd
}

func (m *Module) create() *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create NAME TYPE", "Store credentials from a JSON file or standard input"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(2))
	file := cmd.Flags().String("data-file", "-", "JSON file to read, or - for standard input")
	skipCheck := cmd.Flags().Bool("skip-check", false, "Skip checks when the secret type permits it")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return m.store(cmd.Context(), args[0], args[1], *file, *skipCheck)
	}

	return cmd
}

func (m *Module) store(ctx context.Context, name, kind, file string, skip bool) error {
	client, err := m.api()
	if err != nil {
		return err
	}
	data, err := readData(m.deps.Process.Stdin, file)
	if err != nil {
		return err
	}

	result, err := client.CreateSecretWithResponse(ctx, nil, api.CreateSecretJSONRequestBody{
		Name: name, Type: kind, Data: &data, SkipCheck: &skip,
	})
	if err != nil {
		return err
	}
	if result.JSON201 == nil {
		return errResponse
	}

	return json.NewEncoder(m.deps.Process.Stdout).Encode(result.JSON201)
}

func readData(stdin io.Reader, file string) (common.HiddenJSON, error) {
	source := stdin
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("open secret data: %w", err)
		}
		defer f.Close()
		source = f
	}

	data, err := io.ReadAll(io.LimitReader(source, maxSecretBytes+1))
	if err != nil {
		return nil, errors.New("read secret data failed")
	}

	var object map[string]json.RawMessage
	if len(data) > maxSecretBytes || json.Unmarshal(data, &object) != nil || object == nil {
		return nil, errData
	}

	return common.HiddenJSON(data), nil
}
