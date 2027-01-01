// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vulnscan_test

import (
	"bytes"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

//go:embed testdata/osv-scanner
var fakeScanner []byte

func TestScanVulnerabilities(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("the offline scanner fixture is a shell script")
	}

	path := os.Getenv("AWERK_DEV_TEST_BINARY")
	if path == "" {
		t.Skip("set AWERK_DEV_TEST_BINARY to the linked awerk-dev binary")
	}

	binary, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}

	bin, tree := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "osv-scanner"), fakeScanner, 0o700); err != nil {
		t.Fatal(err)
	}

	files := []string{"go.mod", "pnpm-lock.yaml", "uv.lock"}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(tree, file), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name, finding string
		exit          int
	}{
		{name: "clean"},
		{name: "finding", finding: "1", exit: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stderr bytes.Buffer
			cmd := exec.CommandContext(t.Context(), binary, "scan-vulns")
			cmd.Dir, cmd.Stderr = tree, &stderr
			cmd.Env = append(cmd.Environ(), "PATH="+bin, "FINDING="+tc.finding)
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || stderr.Len() != 0 {
				t.Fatalf("scan failed: %v, stdout %q, stderr %q", err, out, &stderr)
			}

			var want strings.Builder
			for _, file := range files {
				want.WriteString(file + ": 1 packages\n")
				if tc.finding != "" {
					want.WriteString("  VULNERABLE: fixture 1.0.0: CVE-2026-145165, GHSA-42h4-gpjh-8xhf\n")
				}
			}
			if string(out) != want.String() {
				t.Errorf("stdout %q, want %q", out, want.String())
			}
		})
	}
}
