// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package lint_test checks repository workflow conventions.
package lint_test

import (
	"io/fs"
	"os"
	"regexp"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Require bounded jobs on hosted runners. Only the manual cache job uses macOS.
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
				Runner  string `yaml:"runs-on"`
				Timeout uint   `yaml:"timeout-minutes"`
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
		for name, job := range workflow.Jobs {
			if !hostedLinux.MatchString(job.Runner) && !(file == ".github/workflows/mac-cache.yml" && hostedMac.MatchString(job.Runner)) {
				t.Errorf("%s: job %s has runner %q, want a hosted Ubuntu image", file, name, job.Runner)
			}
			if job.Timeout == 0 {
				t.Errorf("%s: job %s needs a timeout", file, name)
			}
		}
	}
}
