// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/awerk/internal/platform/osdrivers/folders"
)

func TestPrepareDirectory(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "parent", "created")
	// A second start finds the directory in place.
	err := errors.Join(folders.PrepareDirectory(path), folders.PrepareDirectory(path))

	info, statErr := os.Stat(path)
	if err != nil || statErr != nil || !info.IsDir() {
		t.Errorf("created: %v, %v, %v", err, info, statErr)
	}
}
