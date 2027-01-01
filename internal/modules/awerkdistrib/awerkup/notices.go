// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkup

import (
	"context"
	"fmt"
	"io"
)

// notices writes what a person should know while a command runs.
type notices struct{ stderr io.Writer }

func (n notices) Waiting(context.Context) {
	_, _ = fmt.Fprintln(n.stderr, "waiting for another awerkup")
}

func (n notices) Downloading(_ context.Context, version string, size int64) {
	const megabyte = 1_000_000

	_, _ = fmt.Fprintf(n.stderr, "downloading %s (%d MB)\n", version, size/megabyte)
}

func (n notices) Warning(_ context.Context, text string) {
	_, _ = fmt.Fprintln(n.stderr, "warning: "+text)
}
