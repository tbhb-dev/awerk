// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package lint_test checks repository workflow conventions.
package lint_test

import (
	"io/fs"
	"os"
	"regexp"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Require bounded jobs on hosted runners. Reserve Windows for release checks on main.
func TestWorkflowJobs(t *testing.T) {
	t.Parallel()

	hostedLinux := regexp.MustCompile(`^ubuntu-(latest|[0-9]{2}\.[0-9]{2})(-arm)?$`)
	hostedMac := regexp.MustCompile(`^macos-(latest|[0-9]+)$`)
	repository := os.DirFS("../..")
	files, err := fs.Glob(repository, ".github/workflows/*.y*ml")
	if err != nil || len(files) == 0 {
		t.Fatalf("could not read workflow files: %v", err)
	}

	for _, file := range files {
		var workflow struct {
			Jobs map[string]struct {
				Runner    string     `yaml:"runs-on"`
				Condition string     `yaml:"if"`
				Strategy  *yaml.Node `yaml:"strategy"`
				Timeout   uint       `yaml:"timeout-minutes"`
			} `yaml:"jobs"`
		}

		text, err := fs.ReadFile(repository, file)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(text, &workflow); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if len(workflow.Jobs) == 0 {
			t.Errorf("%s has no jobs", file)
		}
		const release = ".github/workflows/release.yml"
		if file == release {
			checkReleaseTriggers(t, text)
			job := workflow.Jobs["windows"]
			if job.Runner != "windows-latest" || job.Strategy != nil ||
				job.Condition != "github.event_name == 'push' && github.ref == 'refs/heads/main'" {
				t.Error("run one Windows release check only on a push to main")
			}
		}
		for name, job := range workflow.Jobs {
			windows := file == release && name == "windows"
			mac := file == ".github/workflows/mac-cache.yml" && hostedMac.MatchString(job.Runner)
			if !windows && !mac && !hostedLinux.MatchString(job.Runner) {
				t.Errorf("%s: job %s has runner %q, want a hosted Ubuntu image", file, name, job.Runner)
			}
			if job.Timeout == 0 {
				t.Errorf("%s: job %s needs a timeout", file, name)
			}
		}
	}
}

func checkReleaseTriggers(t *testing.T, text []byte) {
	t.Helper()
	var workflow struct {
		On struct {
			Push struct {
				Branches []string `yaml:"branches"`
				Paths    []string `yaml:"paths"`
			} `yaml:"push"`
		} `yaml:"on"`
		Concurrency struct {
			Group  string `yaml:"group"`
			Cancel bool   `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
	}
	if err := yaml.Unmarshal(text, &workflow); err != nil {
		t.Fatal(err)
	}
	push := workflow.On.Push
	if !slices.Equal(push.Branches, []string{"main"}) || len(push.Paths) == 0 ||
		workflow.Concurrency.Group == "" || workflow.Concurrency.Cancel {
		t.Error("release builds need filtered main pushes and a concurrency group that lets the active build finish")
	}
}
