// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerk adds worker management to the local command line.
package awerk

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"

	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/awerk/sdk/go"
	api "go.tbhb.dev/awerk/sdk/go/workers"
)

// Deps supplies the process and a way to find the server's local socket.
type Deps struct {
	Process cli.Process
	Socket  func() (string, error)
}

// Module prepares worker commands without contacting the server.
type Module struct{ deps Deps }

// New returns the local worker management module.
func New(deps Deps) (*Module, error) {
	if deps.Socket == nil {
		return nil, errors.New("worker commands need the local server socket")
	}
	return &Module{deps: deps}, nil
}

// RegisterCLI adds worker and join-token management commands.
func (m *Module) RegisterCLI(root *cobra.Command) {
	group := groupCommand("worker", "Manage workers on the local server")
	tokens := groupCommand("token", "Manage worker join tokens")
	group.AddCommand(
		m.command("list", "List workers", cobra.NoArgs,
			func(cmd *cobra.Command, wire *api.ClientWithResponses, _ []string) (any, error) {
				reply, err := wire.ListWorkersWithResponse(cmd.Context())
				if err != nil {
					return nil, err
				}
				return reply.JSON200, nil
			}),
		m.command("view WORKER", "Show one worker", cobra.ExactArgs(1),
			func(cmd *cobra.Command, wire *api.ClientWithResponses, args []string) (any, error) {
				reply, err := wire.GetWorkerWithResponse(cmd.Context(), args[0])
				if err != nil {
					return nil, err
				}
				return reply.JSON200, nil
			}),
		m.change("remove WORKER", "Remove a worker", cobra.ExactArgs(1)),
		m.change("cordon WORKER", "Close a worker to new work", cobra.ExactArgs(1)),
		m.change("uncordon WORKER", "Open a worker to new work", cobra.ExactArgs(1)),
		m.change("label WORKER KEY [VALUE]", "Set a label, or remove it when VALUE is omitted", cobra.RangeArgs(2, 3)),
		tokens,
	)
	tokens.AddCommand(
		m.command("list", "List worker token records", cobra.NoArgs,
			func(cmd *cobra.Command, wire *api.ClientWithResponses, _ []string) (any, error) {
				reply, err := wire.ListWorkerTokensWithResponse(cmd.Context())
				if err != nil {
					return nil, err
				}
				return reply.JSON200, nil
			}),
		m.command("create", "Create a worker token and print its join string", cobra.NoArgs,
			func(cmd *cobra.Command, wire *api.ClientWithResponses, _ []string) (any, error) {
				reply, err := wire.CreateWorkerTokenWithResponse(cmd.Context())
				if err != nil {
					return nil, err
				}
				return reply.JSON201, nil
			}),
		m.command("delete TOKEN", "Delete an unused worker token", cobra.ExactArgs(1),
			func(cmd *cobra.Command, wire *api.ClientWithResponses, args []string) (any, error) {
				reply, err := wire.DeleteWorkerTokenWithResponse(cmd.Context(), args[0])
				if err != nil {
					return nil, err
				}
				if reply.StatusCode() != http.StatusNoContent {
					return nil, errors.New("unexpected token delete response")
				}
				return struct{}{}, nil
			}),
	)
	root.AddCommand(group)
}

func groupCommand(use, short string) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cli.WrapArgs(cli.CommandGroupArgs),
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() }}
}

type call func(*cobra.Command, *api.ClientWithResponses, []string) (any, error)

func (m *Module) command(use, short string, args cobra.PositionalArgs, run call) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cli.WrapArgs(args),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := m.deps.Socket()
			if err != nil {
				return err
			}
			transport, err := sdk.New(sdk.Config{
				Socket: path, CheckPeer: func(conn *net.UnixConn) error { return sockets.CheckPeer(conn) },
			})
			if err != nil {
				return err
			}
			wire, err := api.NewClientWithResponses(transport.URL(), api.WithHTTPClient(transport))
			if err != nil {
				return err
			}
			answer, err := run(cmd, wire, args)
			if err != nil {
				return err
			}
			data, err := json.Marshal(answer)
			if err != nil {
				return err
			}
			if string(data) == "null" {
				return errors.New("the server did not return a worker API result")
			}
			_, err = m.deps.Process.Stdout.Write(append(data, '\n'))
			return err
		},
	}
}

func (m *Module) change(use, summary string, args cobra.PositionalArgs) *cobra.Command {
	return m.command(use, summary, args, func(cmd *cobra.Command, wire *api.ClientWithResponses, args []string) (any, error) {
		ctx, ref := cmd.Context(), args[0]
		current, err := wire.GetWorkerWithResponse(ctx, ref)
		if err != nil {
			return nil, err
		}
		if current.JSON200 == nil {
			return nil, errors.New("the server did not return the worker")
		}
		tag := current.HTTPResponse.Header.Get("ETag")
		if tag == "" {
			return nil, errors.New("the server did not return the worker's revision")
		}
		switch cmd.Name() {
		case "remove":
			reply, err := wire.RemoveWorkerWithResponse(ctx, ref, &api.RemoveWorkerParams{IfMatch: tag})
			if err != nil {
				return nil, err
			}
			return reply.JSON200, nil
		case "cordon":
			reply, err := wire.CordonWorkerWithResponse(ctx, ref, &api.CordonWorkerParams{IfMatch: tag})
			if err != nil {
				return nil, err
			}
			return reply.JSON200, nil
		case "uncordon":
			reply, err := wire.UncordonWorkerWithResponse(ctx, ref, &api.UncordonWorkerParams{IfMatch: tag})
			if err != nil {
				return nil, err
			}
			return reply.JSON200, nil
		default:
			patch := api.WorkerPatch{Path: "/labels/" + args[1], Op: api.WorkerPatchOpRemove}
			if len(args) == 3 {
				patch.Op, patch.Value = api.WorkerPatchOpAdd, &args[2]
			}
			reply, err := wire.UpdateWorkerWithApplicationJSONPatchPlusJSONBodyWithResponse(
				ctx, ref, &api.UpdateWorkerParams{IfMatch: tag}, []api.WorkerPatch{patch})
			if err != nil {
				return nil, err
			}
			return reply.JSON200, nil
		}
	})
}
