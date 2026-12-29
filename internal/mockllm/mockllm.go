// Package mockllm is a fake LLM API with canned replies, so development and
// demos need no API key.
package mockllm

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
)

const (
	maxRequestBytes = 1 << 20
	pieceLength     = 4 // characters per event, so placeholders get split
)

var placeholder = regexp.MustCompile(`\[[A-Z]+_\d+\]`)

// Server is the fake API. The zero value is ready to use.
type Server struct {
	Delay     time.Duration         // pause between streamed pieces
	OnRequest func(gateway.Request) // if set, called with each request received
}

// ServeHTTP answers POST /v1/chat/completions.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	var req gateway.Request
	if err != nil || json.Unmarshal(body, &req) != nil || len(req.Messages) == 0 {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if s.OnRequest != nil {
		s.OnRequest(req)
	}

	text := reply(req.Messages[len(req.Messages)-1].Content)
	if req.Stream {
		s.stream(w, r, req.Model, text)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "mock", "object": "chat.completion", "model": req.Model,
		"choices": []any{map[string]any{
			"index": 0, "message": gateway.Message{Role: "assistant", Content: text}, "finish_reason": "stop",
		}},
	})
}

// reply mentions the first placeholder in the prompt, as a real model would.
func reply(prompt string) string {
	p := placeholder.FindString(prompt)
	if p == "" {
		return "This is a canned reply."
	}
	return "Here is a draft to " + p + ":\n\n" +
		"Hi,\n\nThanks for your message. I'll get back to you soon.\n\n" +
		"Shall I change anything before you send it to " + p + "?"
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request, model, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(delta map[string]string, finish any) {
		b, _ := json.Marshal(map[string]any{
			"id": "mock", "object": "chat.completion.chunk", "model": model,
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		_ = http.NewResponseController(w).Flush()
	}
	for chars := []rune(text); len(chars) > 0; {
		n := min(pieceLength, len(chars))
		send(map[string]string{"content": string(chars[:n])}, nil)
		chars = chars[n:]
		select {
		case <-r.Context().Done():
			return
		case <-time.After(s.Delay):
		}
	}
	send(map[string]string{}, "stop")
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}
