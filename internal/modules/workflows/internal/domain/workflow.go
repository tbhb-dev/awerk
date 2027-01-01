// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain enforces the invariants of a workflow.
package domain

import (
	"errors"
	"go.tbhb.dev/awerk/internal/modules/workflows"
	"strings"
	"unicode/utf8"
)

var ErrName = errors.New("a workflow needs a nonblank name of at most 255 characters")

// New accepts the public ID or its suffix and returns a canonical workflow.
func New(id, name string) (workflows.Workflow, error) {
	key, err := workflows.ParseWorkflowID(id)
	if err != nil {
		return workflows.Workflow{}, err
	}
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 255 {
		return workflows.Workflow{}, ErrName
	}
	return workflows.Workflow{ID: key, Name: name}, nil
}
