// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package layers_test checks the module and API boundaries of RFC 0018.
package layers_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	module  = "go.tbhb.dev/awerk/"
	modules = "internal/modules/"
)

var errMissing = errors.New("repository test data is missing")

func TestModules(t *testing.T) {
	t.Parallel()

	repository := os.DirFS("../..")
	dirs, err := fs.ReadDir(repository, modules[:len(modules)-1])
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal(errMissing)
	}

	for _, dir := range dirs {
		if !dir.IsDir() {
			t.Errorf("%s%s belongs inside a module (M1)", modules, dir.Name())
			continue
		}

		doc := path.Join(modules, dir.Name(), "doc.go")
		if _, err := fs.Stat(repository, doc); err != nil {
			t.Errorf("%s is required (M1): %v", doc, err)
		}
	}
}

func TestImports(t *testing.T) {
	t.Parallel()

	repository := os.DirFS("../..")
	for _, root := range []string{"cmd", "internal", "sdk/go"} {
		err := fs.WalkDir(repository, root, func(name string, entry fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case entry.IsDir() && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")):
				return fs.SkipDir
			case entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go"):
				return nil
			}

			file, err := parseGo(repository, name, parser.ImportsOnly)
			if err != nil {
				return err
			}

			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if rule := forbiddenImport(name, imported); rule != "" {
					t.Errorf("%s imports %s, contrary to RFC 0018 rule %s", name, imported, rule)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func forbiddenImport(file, imported string) string {
	local, ok := strings.CutPrefix(imported, module)
	if !ok {
		return ""
	}

	switch {
	case strings.HasPrefix(file, "cmd/") && strings.HasPrefix(local, "cmd/"):
		return "M26"
	case strings.HasPrefix(file, "sdk/") && strings.HasPrefix(local, "internal/"):
		return "M21"
	}

	target, isModule := strings.CutPrefix(local, modules)
	if !isModule {
		return ""
	}

	name, packageName, _ := strings.Cut(target, "/")
	switch {
	case strings.HasPrefix(file, "internal/platform/") &&
		target != "faults" && target != "shared":
		return "M20"
	case strings.HasPrefix(file, "internal/httpapi/") && packageName != "" &&
		!slices.Contains([]string{"actions", "alarms", "faults", "settings"}, packageName):
		return "M50"
	case strings.HasPrefix(packageName, "internal/") && !strings.HasPrefix(file, modules+name+"/"):
		return "M14"
	}
	return ""
}

func parseGo(repository fs.FS, name string, mode parser.Mode) (*ast.File, error) {
	code, err := fs.ReadFile(repository, name)
	if err != nil {
		return nil, err
	}
	return parser.ParseFile(token.NewFileSet(), name, code, mode|parser.SkipObjectResolution)
}

func goFile(text string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(text)}
}
