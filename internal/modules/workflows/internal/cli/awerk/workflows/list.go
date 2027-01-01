// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflows

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/platform/cli"
	sdk "go.tbhb.dev/awerk/sdk/go"
	"go.tbhb.dev/awerk/sdk/go/workflows"
)

var errWorkflowList = errors.New("unexpected workflow list response")

func New(process cli.Process) *cobra.Command {
	group := new(cobra.Command)
	group.Use = "workflows"
	group.Short = "Work with workflows"

	list := new(cobra.Command)
	list.Use = "list"
	list.Short = "List workflows as JSON"
	list.Args = cli.WrapArgs(cobra.NoArgs)
	port := list.Flags().Uint16("port", 8421, "Local server port")
	list.RunE = func(cmd *cobra.Command, _ []string) error {
		return listWorkflows(cmd, process, *port)
	}
	group.AddCommand(list)

	return group
}

func listWorkflows(cmd *cobra.Command, process cli.Process, port uint16) error {
	server := "http://127.0.0.1:" + strconv.Itoa(int(port))
	client, err := sdk.New(sdk.Config{Address: server})
	if err != nil {
		return err
	}

	api, err := workflows.NewClientWithResponses(client.URL(), workflows.WithHTTPClient(client))
	if err != nil {
		return err
	}

	response, err := api.ListWorkflowsWithResponse(cmd.Context())
	if err != nil {
		return err
	}

	if response.JSON200 == nil {
		return errWorkflowList
	}

	return json.NewEncoder(process.Stdout).Encode(response.JSON200)
}
