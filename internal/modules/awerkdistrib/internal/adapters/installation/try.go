// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	release "go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/domain"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/files"
)

// Tells the errortype analyzer how ExitError is used.
var _ error = (*exec.ExitError)(nil)

var (
	errChecked = errors.New("it didn't find and verify a release")
	errMissing = errors.New("it's missing or can't run")
	errAnswer  = errors.New("it gives another version")
)

// Try tries the programs of version that link leads to, or its awerkup.
func (i Installation) Try(ctx context.Context, link release.Program, version string) error {
	if link == release.Updater {
		return i.tryCheck(ctx, version)
	}

	return i.tryPrograms(ctx, version)
}

// tryPrograms checks the release version reported by each shipped command.
func (i Installation) tryPrograms(ctx context.Context, version string) error {
	folder := i.Folder(version)
	if _, err := os.Stat(folder); err != nil {
		return fmt.Errorf("find the programs of %s: %w", version, err)
	}

	for _, name := range []string{"awerk", "awerk-server", "awerk-worker"} {
		file := i.driver.Executable(name)
		path := filepath.Join(folder, file)
		info, err := os.Lstat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s of %s: %w", file, version, err)
		}
		if err != nil || !runs(info) {
			return fmt.Errorf("%s of %s: %w", file, version, errMissing)
		}

		answer, err := tryProgram(ctx, os.Environ(), path, "--version")
		if err == nil && strings.TrimSpace(answer) != version {
			err = fmt.Errorf("%w: %.100q", errAnswer, answer)
		}
		if err != nil {
			return fmt.Errorf("%s of %s: %w", file, version, err)
		}
	}

	return nil
}

// tryCheck lets version's awerkup check for an update, so that it reads the state
// and the list, and verifies a release. It gets a copy of the state in a home
// folder of its own, so it can't spoil the state for the old one.
func (i Installation) tryCheck(ctx context.Context, version string) error {
	home, err := i.emptyStaging()
	if err != nil {
		return err
	}

	defer func() { _ = os.RemoveAll(home) }()

	env := map[string]string{"HOME": home, "XDG_DATA_HOME": home, "LOCALAPPDATA": home}

	folders, err := i.driver.Folders(func(name string) (string, bool) {
		value, found := env[name]

		return value, found
	})
	if err == nil {
		err = files.MakePrivate(i.State())
	}

	if err == nil {
		err = os.CopyFS(New(folders, i.driver).State(), os.DirFS(i.State()))
	}

	if err != nil {
		return fmt.Errorf("copy the state: %w", err)
	}

	environ := os.Environ()
	for name, value := range env {
		environ = append(environ, name+"="+value)
	}

	path := filepath.Join(i.Folder(version), i.driver.Executable("awerkup"))

	err = checked(tryProgram(ctx, environ, path, "check", "--json"))
	if err != nil {
		return fmt.Errorf("try awerkup check of %s: %w", version, err)
	}

	return nil
}

// checked fails unless awerkup check --json says that nothing is installed and that
// it found and verified a release. In an empty home folder, nothing else is right,
// so a program that does nothing and reports success fails too.
func checked(out string, err error) error {
	const updateFound = 100

	exit, exited := errors.AsType[*exec.ExitError](err)
	if err != nil && (!exited || exit.ExitCode() != updateFound) {
		return errors.Join(err)
	}

	//nolint:tagliatelle // As awerkup check writes it.
	var found struct {
		SchemaVersion string `json:"schema_version"`
		Current       string `json:"current"`
		Updater       string `json:"updater"`
		Newest        string `json:"newest"`
		Update        bool   `json:"update"`
	}

	if err == nil || json.Unmarshal([]byte(out), &found) != nil || found.SchemaVersion != "v1" ||
		found.Current+found.Updater != "" || found.Newest == "" || !found.Update {
		return fmt.Errorf("%w: %.200q", errChecked, out)
	}

	return nil
}

// runs reports whether a file is a program. Windows has no execute bit, but there
// the name of each program ends in .exe.
func runs(info os.FileInfo) bool {
	const execute = 0o111

	return info.Mode().IsRegular() &&
		(info.Mode()&execute != 0 || filepath.Ext(info.Name()) == ".exe")
}
