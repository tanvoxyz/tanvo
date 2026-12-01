package cli

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/spf13/cobra"
)

// healthTimeout bounds a health check.
const healthTimeout = 5 * time.Second

// newHealth is `tanvo health`: the health check of a container whose image
// has no HTTP client, such as Docker Compose's healthcheck. It reads only
// TANVO_HTTP_ADDR, not the whole configuration, so that it runs in the
// server's container whatever its settings.
func newHealth(env *Env) *cobra.Command {
	var addr, path string
	cmd := &cobra.Command{
		Use:   "health",
		Short: "Check that the server on this host is ready (exit 0) or not (exit 1)",
		Long: "GET the server's /readyz (or --path) on the loopback, at the port of --addr\n" +
			"(default $TANVO_HTTP_ADDR, else :8080), and exit 0 on a 200 answer.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if addr == "" {
				addr = lookupEnv(env, "TANVO_HTTP_ADDR")
			}
			if addr == "" {
				addr = ":8080"
			}
			return checkHealth(cmd.Context(), addr, path)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "", "the server's listen address (default $TANVO_HTTP_ADDR, else :8080)")
	cmd.Flags().StringVar(&path, "path", "/readyz", "the path to check: /readyz (dependencies reachable) or /healthz (process up)")
	return cmd
}

// checkHealth GETs path from the server listening on addr, through the
// loopback when addr names no host or every interface.
func checkHealth(ctx context.Context, addr, path string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("--addr %q: %w", addr, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	url := "http://" + net.JoinHostPort(host, port) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("health: %w", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("health: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health: %s answered %s", url, res.Status)
	}
	return nil
}
