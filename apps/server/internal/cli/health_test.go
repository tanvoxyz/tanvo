package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/readyz" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	_, port, _ := strings.Cut(addr, ":")

	tests := []struct {
		name string
		args []string
		env  []string
		ok   bool
	}{
		{"healthz by flag", []string{"health", "--addr", addr, "--path", "/healthz"}, []string{}, true},
		{"readyz unavailable", []string{"health", "--addr", addr}, []string{}, false},
		{"port from the environment", []string{"health", "--path", "/healthz"}, []string{"TANVO_HTTP_ADDR=:" + port}, true},
		{"nothing listening", []string{"health", "--addr", "127.0.0.1:1"}, []string{}, false},
		{"bad address", []string{"health", "--addr", "8080"}, []string{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			err := Run(context.Background(), tt.args, Env{Environ: tt.env, Stdout: &out, Stderr: &out})
			if (err == nil) != tt.ok {
				t.Errorf("err got = %v, want = ok %v", err, tt.ok)
			}
		})
	}
}
