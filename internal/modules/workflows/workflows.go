// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflows

import (
	"time"

	"go.tbhb.dev/awerk/internal/platform/typeid"
)

const IDPrefix = "workflow"

// WorkflowID identifies a workflow independently of its name.
type WorkflowID string

func NewWorkflowID(now time.Time, random [10]byte) WorkflowID {
	return WorkflowID(typeid.New(IDPrefix, now, random))
}

func ParseWorkflowID(value string) (WorkflowID, error) {
	id, err := typeid.Parse(IDPrefix, value)
	return WorkflowID(id), err
}

// Workflow describes a stored workflow.
type Workflow struct {
	ID   WorkflowID
	Name string
}
