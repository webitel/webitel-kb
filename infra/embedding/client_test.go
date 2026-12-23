package embedding

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/webitel/webitel-go-kit/infra/transport/egress"
	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
)

// testClient reaches the test servers, which listen on the loopback.
func testClient(t *testing.T) *httpclient.Client {
	t.Helper()

	return testClientAllowing(t, "127.0.0.1")
}

func testClientAllowing(t *testing.T, allow ...string) *httpclient.Client {
	t.Helper()

	client, err := NewHTTPClient(egress.Policy{Allow: allow}, httpclient.ProxyConfig{})
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}

	return client
}

func TestClientRetriesOn503ThenSucceeds(t *testing.T) {
	var calls int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		_ = json.NewEncoder(w).Encode(map[string]string{"ok": "yes"})
	}))
	defer srv.Close()

	var out map[string]string
	if err := doJSON(context.Background(), testClient(t), http.MethodPost, srv.URL, nil, map[string]string{}, &out); err != nil {
		t.Fatalf("doJSON: %v", err)
	}

	if out["ok"] != "yes" {
		t.Errorf("out = %v", out)
	}

	if got := atomic.LoadInt32(&calls); got != 3 {
		t.Errorf("calls = %d, want 3 (2 retries)", got)
	}
}

func TestClientNonRetryableError(t *testing.T) {
	var calls int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		http.Error(w, "bad request body", http.StatusBadRequest)
	}))
	defer srv.Close()

	var out map[string]string

	err := doJSON(context.Background(), testClient(t), http.MethodPost, srv.URL, nil, map[string]string{}, &out)

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("want APIError 400, got %v", err)
	}

	if apiErr.Body == "" {
		t.Error("APIError body should carry the response snippet")
	}

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("calls = %d, want 1 (400 not retried)", got)
	}
}

func TestClientRefusesAddress(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "http://10.0.0.1/v1/embeddings", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	addr := srv.Listener.Addr().String()
	_, port, _ := net.SplitHostPort(addr)

	tests := []struct {
		name      string
		endpoint  string
		allow     []string
		wantCalls int32
	}{
		{name: "loopback", endpoint: srv.URL},
		{name: "metadata service", endpoint: "http://169.254.169.254/"},
		{name: "private address", endpoint: "http://10.0.0.1"},
		{name: "name of a private address", endpoint: "http://localhost:" + port},
		{name: "allowed address on another port", endpoint: srv.URL, allow: []string{"127.0.0.1:1"}},
		{name: "redirect to a private address", endpoint: srv.URL, allow: []string{addr}, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls.Store(0)

			_, err := NewEndpoint(testClientAllowing(t, tt.allow...)).Embed(t.Context(), EmbedRequest{
				Endpoint: tt.endpoint, Texts: []string{"a"},
			})
			if !errors.Is(err, egress.ErrDenied) {
				t.Fatalf("Embed error = %v, want egress.ErrDenied", err)
			}

			if got := calls.Load(); got != tt.wantCalls {
				t.Errorf("calls = %d, want %d", got, tt.wantCalls)
			}
		})
	}
}

func TestClientLimitsResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		chunk := make([]byte, 1<<20)
		for range 33 {
			_, _ = w.Write(chunk)
		}
	}))
	defer srv.Close()

	err := doJSON(t.Context(), testClient(t), http.MethodPost, srv.URL, nil, map[string]string{}, &struct{}{})
	if !errors.Is(err, httpclient.ErrResponseTooLarge) {
		t.Fatalf("doJSON error = %v, want ErrResponseTooLarge", err)
	}
}

func TestClientDropsKeyOnRedirect(t *testing.T) {
	var got http.Header

	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header }))
	defer target.Close()

	_, port, _ := net.SplitHostPort(target.Listener.Addr().String())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://localhost:"+port, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	_, _ = NewAzure(testClientAllowing(t, "127.0.0.1", "localhost")).Embed(t.Context(), EmbedRequest{
		Endpoint: srv.URL, APIKey: "k", Texts: []string{"a"},
	})

	if got == nil || got.Get(azureKeyHeader) != "" {
		t.Fatalf("headers after the redirect = %v, want them without the key", got)
	}
}
