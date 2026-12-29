// Command gateway starts the HTTP server.
package main

import (
	"cmp"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
)

func main() {
	gw := &gateway.Gateway{
		Detector: gateway.Regex{},
		Policy:   gateway.RedactEmails{},
		Provider: gateway.NewHTTPProvider(cmp.Or(os.Getenv("PROVIDER_URL"), "http://localhost:9000"), client()),
	}

	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("LISTEN_ADDR"), "127.0.0.1:8080"),
		Handler:           gw.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
	}
	slog.Info("gateway listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// client does not follow redirects, which could resend a prompt elsewhere. It
// limits the wait for a reply to start, but not how long a stream can run.
func client() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 60 * time.Second
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
