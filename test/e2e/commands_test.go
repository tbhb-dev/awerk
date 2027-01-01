// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package e2e_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func command(t *testing.T, variable string, args ...string) *exec.Cmd {
	t.Helper()

	path := os.Getenv(variable)
	if path == "" {
		t.Skipf("set %s to the path of the linked binary", variable)
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}

	return exec.CommandContext(t.Context(), absolute, args...)
}

func output(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || stderr.Len() > 0 {
		t.Fatalf("%v: %v, stderr %q", cmd.Args, err, &stderr)
	}

	return string(out)
}

func TestHelpAndVersion(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, variable string
	}{
		{"awerk", "AWERK_CLI_TEST_BINARY"},
		{"awerk-server", "AWERK_SERVER_TEST_BINARY"},
		{"awerk-worker", "AWERK_WORKER_TEST_BINARY"},
		{"awerkup", "AWERK_UP_TEST_BINARY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			version := output(t, command(t, tc.variable, "version"))
			if label := strings.TrimSpace(version); label == "" || strings.ContainsAny(label, " \t\n") {
				t.Fatalf("invalid version output %q", version)
			}

			if got := output(t, command(t, tc.variable, "--version")); got != version {
				t.Errorf("--version printed %q, version printed %q", got, version)
			}

			if help := output(t, command(t, tc.variable, "--help")); !strings.Contains(help, "Usage:") {
				t.Errorf("--help omitted usage: %q", help)
			}
		})
	}
}

func TestUpdaterRequiresProvisionedTrust(t *testing.T) {
	t.Parallel()

	for _, action := range []string{"check", "install", "update"} {
		var stderr bytes.Buffer

		cmd := command(t, "AWERK_UP_TEST_BINARY", action)
		cmd.Dir = t.TempDir()
		cmd.Env = append(cmd.Environ(), "HOME="+cmd.Dir, "XDG_DATA_HOME="+cmd.Dir, "LOCALAPPDATA="+cmd.Dir)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 ||
			len(out) != 0 || !strings.Contains(stderr.String(), "awerk release feed trust is not configured") {
			t.Errorf("%s: %v, stdout %q, stderr %q", action, err, out, &stderr)
		}
	}
}

func TestReleaseList(t *testing.T) {
	t.Parallel()

	const binary = "AWERK_RELEASE_TEST_BINARY"

	folder := t.TempDir()
	rootFile := filepath.Join(folder, "1.root.json")
	keys := output(t, command(t, binary, "root", "create", "--root", rootFile))

	var created struct {
		Online string `json:"online"`
	}
	if err := json.Unmarshal([]byte(keys), &created); err != nil || created.Online == "" {
		t.Fatal("root create did not return an online signing key")
	}

	body := `{"version":"v0.1.0-dev.1","commit":"` + strings.Repeat("c", 40) + `","sequence":1,
"identity":"https://example.test/workflow","platforms":{"linux_amd64":{
"address":"registry.example.test/awerk@sha256:` + strings.Repeat("a", 64) + `",
"digest":"sha256:` + strings.Repeat("b", 64) + `","size":10}}}`
	descriptor := filepath.Join(folder, "release.json")
	if err := os.WriteFile(descriptor, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	listDir := filepath.Join(folder, "list")
	publish := command(t, binary, "list", "publish", "--dir", listDir, "--root", rootFile, "--release", descriptor)
	publish.Env = append(publish.Environ(), "RELEASE_LIST_KEY="+created.Online)
	output(t, publish)

	if _, err := os.Stat(filepath.Join(listDir, "metadata", "timestamp.json")); err != nil {
		t.Fatal(err)
	}

	renew := command(t, binary, "list", "renew", "--dir", listDir, "--root", rootFile)
	renew.Env = append(renew.Environ(), "RELEASE_LIST_KEY="+created.Online)
	if got := output(t, renew); got != "signed timestamp\n" {
		t.Errorf("list renew printed %q", got)
	}
}
