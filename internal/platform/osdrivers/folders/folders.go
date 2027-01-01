// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders finds and creates awerk's folders on the system that a program is
// built for.
package folders

import (
	"fmt"
	"os"
)

// privateMode gives a directory to its owner alone.
const privateMode os.FileMode = 0o700

// PrepareDirectory creates a private directory. Linux and macOS also refuse a
// symbolic link or another user's directory, and set the mode to 0700. Windows gives the
// directory that it creates an access list of its own, and leaves one that's there as it
// is, so whoever relies on the list reads it back with files.CheckPrivate.
func PrepareDirectory(path string) error {
	err := makeDirectory(path)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return secure(path)
}
