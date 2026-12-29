// Command mockprovider runs a fake LLM API with canned replies.
package main

import (
	"cmp"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/mockllm"
)

func main() {
	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("LISTEN_ADDR"), "127.0.0.1:9000"),
		Handler:           &mockllm.Server{Delay: 30 * time.Millisecond},
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("mock provider listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
