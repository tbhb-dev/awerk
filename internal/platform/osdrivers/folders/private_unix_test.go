// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package folders_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/awerk/internal/platform/osdrivers/folders"
)

func TestPrepareDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	open, link := filepath.Join(root, "open"), filepath.Join(root, "link")

	mode := func() os.FileMode {
		t.Helper()

		info, err := os.Stat(open)
		if err != nil {
			t.Fatal(err)
		}

		return info.Mode().Perm()
	}

	err := errors.Join(
		os.Mkdir(open, 0o700),
		os.Chmod(open, 0o755), // #nosec G302 -- Exercise the refusal and the repair.
		os.Symlink(open, link),
	)
	if err != nil {
		t.Fatal(err)
	}

	err = folders.PrepareDirectory(link)
	if err == nil || mode() != 0o755 {
		t.Errorf("symbolic link: %v, mode %v", err, mode())
	}

	err = folders.PrepareDirectory(open)
	if err != nil || mode() != 0o700 {
		t.Errorf("repair: %v, mode %v", err, mode())
	}

	// Root owns this directory.
	if os.Geteuid() == 0 {
		return
	}

	err = folders.PrepareDirectory("/")
	if err == nil || !strings.Contains(err.Error(), `"/" must belong to the current user`) {
		t.Errorf("another user's directory: %v", err)
	}
}
