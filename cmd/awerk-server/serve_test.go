// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/awerk/internal/platform/cli"
)

func TestServeLoopback(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	reader, writer := io.Pipe()
	defer reader.Close()

	done := make(chan int, 1)
	go func() {
		defer writer.Close()
		done <- run(ctx, cli.Process{
			Args:   []string{"serve", "--port", "0"},
			Stdout: writer, Stderr: io.Discard, Version: "test",
		})
	}()

	started := make(chan string, 1)
	go func() {
		address, _ := bufio.NewReader(reader).ReadString('\n')
		started <- strings.TrimSpace(address)
	}()

	var address string
	select {
	case address = <-started:
	case <-ctx.Done():
		t.Fatal("server did not report its address", ctx.Err())
	}

	if !strings.HasPrefix(address, "http://127.0.0.1:") {
		t.Fatalf("server address is %q", address)
	}

	client := &http.Client{Timeout: time.Second}
	defer client.CloseIdleConnections()

	for _, tc := range []struct {
		path string
		code int
		body string
	}{
		{path: "/api/v1/workflows", code: http.StatusOK, body: `{"workflows":[]}`},
		{path: "/api/v1/secrets", code: http.StatusNotFound},
		{path: "/api/v1/system/status", code: http.StatusNotFound},
	} {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}

		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}

		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}

		if response.StatusCode != tc.code || tc.body != "" && strings.TrimSpace(string(body)) != tc.body {
			t.Errorf("%s returned HTTP %d with body %q", tc.path, response.StatusCode, body)
		}
	}

	cancel()

	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("server exited with status %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}
