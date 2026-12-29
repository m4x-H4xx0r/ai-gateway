// Command demo shows what the gateway does to a prompt. It runs the gateway
// and a mock provider in one process, so it needs no setup or API key.
//
// It prints prompts to the terminal, so use made-up data.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
	"github.com/uoft-tmi/ai-gateway/internal/mockllm"
)

func main() {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	prompts := []string{
		"Write a reply to jane@example.com",
		"Why does my key sk-" + strings.Repeat("x", 24) + " not work?",
	}
	if len(os.Args) > 1 {
		prompts = []string{strings.Join(os.Args[1:], " ")}
	}
	for _, p := range prompts {
		if err := run(os.Stdout, p, 30*time.Millisecond); err != nil {
			fmt.Fprintln(os.Stderr, "demo failed:", err)
			os.Exit(1)
		}
	}
}

// run sends one prompt through the gateway and prints each step.
func run(out io.Writer, prompt string, delay time.Duration) error {
	received := make(chan string, 1)
	provider := httptest.NewServer(&mockllm.Server{
		Delay:     delay,
		OnRequest: func(r gateway.Request) { received <- r.Messages[0].Content },
	})
	defer provider.Close()
	gw := httptest.NewServer((&gateway.Gateway{
		Detector: gateway.Regex{},
		Policy:   gateway.RedactEmails{},
		Provider: gateway.NewHTTPProvider(provider.URL, provider.Client()),
	}).Handler())
	defer gw.Close()

	body, err := json.Marshal(gateway.Request{
		Model: "mock", Stream: true,
		Messages: []gateway.Message{{Role: "user", Content: prompt}},
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "\nYOU SENT\n  %s\n", prompt)
	resp, err := http.Post(gw.URL+"/v1/chat/completions", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	fmt.Fprint(out, "\nAI PROVIDER RECEIVED\n")
	select {
	case text := <-received:
		fmt.Fprintf(out, "  %s\n", text)
	default:
		fmt.Fprintln(out, "  (nothing)")
	}

	fmt.Fprint(out, "\nYOU GOT BACK\n  ")
	defer fmt.Fprint(out, "\n\n"+strings.Repeat("-", 60)+"\n")
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(out, "%s (%s)", http.StatusText(resp.StatusCode), resp.Header.Get("X-Gateway-Action"))
		return nil
	}
	return printReply(out, resp.Body)
}

func printReply(out io.Writer, body io.Reader) error {
	lines := bufio.NewScanner(body)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			return nil
		}
		var event struct {
			Choices []struct {
				Delta gateway.Message `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return err
		}
		for _, c := range event.Choices {
			fmt.Fprint(out, strings.ReplaceAll(c.Delta.Content, "\n", "\n  "))
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
