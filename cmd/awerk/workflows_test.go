// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/awerk/internal/platform/cli"
)

func TestWorkflowList(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, contentType, body, want, diagnostic string
		status, exit                              int
	}{
		{
			name: "empty list", contentType: "application/json", body: `{"workflows":[]}`,
			want: "{\"workflows\":[]}\n", status: http.StatusOK,
		},
		{
			name: "problem", contentType: "application/problem+json", status: http.StatusForbidden,
			body:       `{"code":"NotAllowed","detail":"workflow listing denied"}`,
			diagnostic: "workflow listing denied", exit: 1,
		},
		{
			name: "unexpected content type", contentType: "text/plain", status: http.StatusOK,
			body: "invalid", diagnostic: "unexpected workflow list response", exit: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/v1/workflows" {
					t.Errorf("got %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer server.Close()

			_, port, err := net.SplitHostPort(server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			code := run(t.Context(), cli.Process{
				Args:   []string{"workflows", "list", "--port", port},
				Stdout: &stdout, Stderr: &stderr, Version: "test",
			})
			if code != tc.exit || stdout.String() != tc.want ||
				!strings.Contains(stderr.String(), tc.diagnostic) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
			}
		})
	}
}
