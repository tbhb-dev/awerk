// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkup_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/awerkup"
	"go.tbhb.dev/awerk/internal/platform/cli"
	"go.tbhb.dev/awerk/internal/platform/program"
	clitest "go.tbhb.dev/awerk/internal/platform/testutil/cli"
)

func TestMissingReleaseTrust(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"check", "install", "update"} {
		var stdout, stderr strings.Builder
		code := prepareCLI(awerkup.Deps{}, []string{command}, &stdout, &stderr)(t.Context())
		if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "awerk release feed trust is not configured") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", command, code, &stdout, &stderr)
		}
	}
}

func prepareCLI(
	deps awerkup.Deps,
	args []string,
	stdout, stderr io.Writer,
) func(context.Context) int {
	deps.Process.Args = append([]string{}, args...)
	deps.Process.Stdout = stdout
	deps.Process.Stderr = stderr
	deps.Process.LookupEnv = os.LookupEnv
	deps.Process.Version = cmp.Or(deps.Process.Version, "dev")

	var mode cli.OutputMode

	err := program.Hold(deps.Process.Version)
	if err != nil {
		return func(context.Context) int { return cli.Exit(err, stderr, mode) }
	}

	mod, err := awerkup.New(deps)
	if err != nil {
		return func(context.Context) int { return cli.Exit(err, stderr, mode) }
	}

	root := newRootCommand(deps.Process)
	output := mod.RegisterCLI(root)
	root.SetArgs(deps.Process.Args)

	return func(ctx context.Context) int {
		ran, err := root.ExecuteContextC(ctx)
		if _, usage := errors.AsType[*cli.FlagError](err); usage {
			mode = output.UsageMode(ran, err, deps.Process.Args, deps.Process.Getenv)
		}

		if err != nil && mod.Expired() {
			err = fmt.Errorf("awerkup stopped after ten minutes: %w", err)
		}

		return cli.Exit(err, stderr, mode)
	}
}

func newRootCommand(process cli.Process) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "awerkup", "Install and update awerk"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	showVersion := cmd.Flags().Bool("version", false, "Print the awerkup version")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if *showVersion {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), process.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		}

		return cmd.Help()
	}
	cmd.SetOut(process.Stdout)
	cmd.SetErr(process.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)
	cmd.AddCommand(cli.NewCmdVersion(cmd.Name(), process, nil))

	return cmd
}

func usageObject(message string) string {
	return `{"code":"usage","exit_code":1,"hint":"awerkup check --help","message":"` + message +
		`","schema_version":"v1"}` + "\n"
}

func TestTree(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	process := cli.Process{
		Args: nil, Stdin: nil, Stdout: &stdout, Stderr: &stderr, Version: "dev",
		LookupEnv: func(string) (string, bool) { return "", false },
	}
	deps := awerkup.Deps{
		Process: process, List: "", Root: nil, Transport: nil, Verifier: nil, Limit: 0,
	}

	mod, err := awerkup.New(deps)
	if err != nil {
		t.Fatal(err)

		return
	}

	cmd := newRootCommand(process)
	mod.RegisterCLI(cmd)
	clitest.CheckTree(t, cmd)
}

func TestUsage(t *testing.T) {
	// An agent that runs this test has a variable that chooses JSON.
	t.Setenv("AWERK_OUTPUT", "plain")

	for _, testCase := range []struct {
		args     []string
		stdout   string
		stderr   string
		exitCode int
	}{
		{[]string{"version"}, "v1.2.3\n", "", 0},
		{[]string{"--version"}, "v1.2.3\n", "", 0},
		{nil, "", "", 0},
		{[]string{"unknown"}, "", "error: usage: unknown command \"unknown\" for \"awerkup\"\n", 1},
		{strings.Fields("install --json"), "", "error: usage: unknown flag: --json\n", 1},
		{strings.Fields("check --jsn"), "", "error: usage: unknown flag: --jsn\n", 1},
		{strings.Fields("check --jsn --json"), "", usageObject("unknown flag: --jsn"), 1},
		{
			strings.Fields("check --json now"), "",
			usageObject(`unknown command \"now\" for \"awerkup check\"`), 1,
		},
	} {
		var stdout, stderr strings.Builder

		var deps awerkup.Deps

		deps.Process.Version = "v1.2.3"

		code := prepareCLI(deps, testCase.args, &stdout, &stderr)(t.Context())
		if code != testCase.exitCode || stderr.String() != testCase.stderr {
			t.Errorf("runCLI(%q): exit %d, stderr %q", testCase.args, code, stderr.String())
		}

		out := stdout.String()
		if testCase.args == nil {
			if !strings.Contains(out, "Usage:") || !strings.Contains(out, "version") {
				t.Errorf("runCLI(%q): expected help, got %q", testCase.args, out)
			}
		} else if out != testCase.stdout {
			t.Errorf("runCLI(%q): stdout %q, want %q", testCase.args, out, testCase.stdout)
		}
	}
}
