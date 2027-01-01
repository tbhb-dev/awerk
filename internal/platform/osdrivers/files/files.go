// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package files protects, locks and resolves files and directories.
package files

import "fmt"

// MakePrivate makes folder and its missing parents, or closes folder to other
// accounts if it exists.
func MakePrivate(folder string) error { return makePrivate(folder) }

// OwnedDir makes folder unless it exists. Its parent must exist. Linux and macOS
// refuse a link, and a folder that another account owns or that others can open.
// Windows refuses a link or a file, and closes the folder as MakePrivate does.
func OwnedDir(folder string) error { return ownedDir(folder) }

// CheckOwnedDir refuses what OwnedDir refuses, and a missing folder. It makes and
// changes nothing. On Windows, it always returns errors.ErrUnsupported.
func CheckOwnedDir(folder string) error { return checkOwnedDir(folder) }

// Resolve returns the path of the file that path leads to, through each link on
// the way.
func Resolve(path string) (string, error) { return resolve(path) }

func wrap(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}

	return nil
}
