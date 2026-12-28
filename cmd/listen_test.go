package cmd

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	envListenChild      = "AMP_LISTEN_TEST_CHILD"
	envListenForwardURL = "AMP_LISTEN_TEST_FORWARD_URL"
	envListenBody       = "AMP_LISTEN_TEST_BODY"
	childStatusPrefix   = "child-status="
)

// TestHandleWebhookChild is the body of the subprocess started by runHandleWebhookChild.
// handleWebhook reports problems through logger.Fatal*, which calls os.Exit, so the
// handler has to run out of process for the parent to observe an exit.
// It is a no-op unless the parent set envListenChild.
func TestHandleWebhookChild(t *testing.T) {
	t.Parallel()

	if os.Getenv(envListenChild) == "" {
		t.Skip("only runs as a subprocess of TestHandleWebhookDoesNotExit")
	}

	forwardURL = os.Getenv(envListenForwardURL)

	req := httptest.NewRequestWithContext(
		t.Context(), http.MethodPost, "/", strings.NewReader(os.Getenv(envListenBody)))
	rec := httptest.NewRecorder()

	handleWebhook(rec, req)

	fmt.Fprintf(os.Stdout, "%s%d\n", childStatusPrefix, rec.Code)
}

// runHandleWebhookChild runs handleWebhook in a subprocess and returns its combined output and
// exit error. The child prints the status code the handler wrote.
func runHandleWebhookChild(t *testing.T, forward, body string) (string, error) {
	t.Helper()

	//nolint:gosec // os.Args[0] is this test binary, re-run to isolate os.Exit.
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHandleWebhookChild$")

	cmd.Env = append(os.Environ(),
		envListenChild+"=1",
		envListenForwardURL+"="+forward,
		envListenBody+"="+body,
	)

	var out bytes.Buffer

	cmd.Stdout = &out
	cmd.Stderr = &out

	err := cmd.Run()

	return out.String(), err
}

func TestHandleWebhookDoesNotExit(t *testing.T) {
	t.Parallel()

	t.Run("non-json body is still forwarded", func(t *testing.T) {
		t.Parallel()

		const payload = "this is not json"

		var received atomic.Value

		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			data, _ := io.ReadAll(r.Body)
			received.Store(string(data))
			w.WriteHeader(http.StatusAccepted)
		}))
		defer upstream.Close()

		out, err := runHandleWebhookChild(t, upstream.URL, payload)
		if err != nil {
			t.Fatalf("handleWebhook killed the process on a non-JSON body: %v\n%s", err, out)
		}

		if !strings.Contains(out, childStatusPrefix+"202") {
			t.Errorf("expected upstream status 202 to be relayed, got:\n%s", out)
		}

		if got, _ := received.Load().(string); got != payload {
			t.Errorf("upstream received %q, want %q", got, payload)
		}
	})

	t.Run("forward target down still returns 200", func(t *testing.T) {
		t.Parallel()

		upstream := httptest.NewServer(http.NotFoundHandler())
		forward := upstream.URL

		upstream.Close() // nothing is listening on forward any more

		out, err := runHandleWebhookChild(t, forward, `{"ok":true}`)
		if err != nil {
			t.Fatalf("handleWebhook killed the process when forwarding failed: %v\n%s", err, out)
		}

		if !strings.Contains(out, childStatusPrefix+"200") {
			t.Errorf("expected 200 to the original sender, got:\n%s", out)
		}
	})
}
