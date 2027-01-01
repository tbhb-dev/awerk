// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package systems_test checks that first-party Go packages match the release targets.
package systems_test

import (
	"go/build"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
)

func TestLinuxReleasePackages(t *testing.T) {
	t.Parallel()

	repository := os.DirFS("../..")
	for _, root := range []string{"cmd", "internal", "sdk/go"} {
		packages := map[string][]string{}
		err := fs.WalkDir(repository, root, func(name string, entry fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case entry.IsDir() && (entry.Name() == "osdrivers" || entry.Name() == "testdata" ||
				strings.HasPrefix(entry.Name(), ".")):
				return fs.SkipDir
			case !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"):
				folder := path.Dir(name)
				packages[folder] = append(packages[folder], path.Base(name))
			}
			return nil
		})
		if err != nil || len(packages) == 0 {
			t.Fatalf("could not read packages in %s: %v", root, err)
		}

		for _, arch := range []string{"amd64", "arm64"} {
			target := build.Default
			target.GOOS, target.GOARCH, target.CgoEnabled = "linux", arch, false
			target.JoinPath = path.Join
			target.OpenFile = func(name string) (io.ReadCloser, error) { return repository.Open(name) }

			for folder, names := range packages {
				matched := false
				for _, name := range names {
					included, err := target.MatchFile(folder, name)
					if err != nil {
						t.Fatal(err)
					}
					matched = matched || included
				}
				if !matched {
					t.Errorf("%s has no production Go source for linux/%s", folder, arch)
				}
			}
		}
	}
}
