package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const maxEventBytes = 1 << 20

// restoreReply puts the original values back into a complete reply.
func restoreReply(reply json.RawMessage, red *redaction) (json.RawMessage, error) {
	if red == nil {
		return reply, nil
	}
	return editContent(reply, "message", func(_ string, text string, _ bool) string {
		return red.restore(text)
	})
}

// streamReply copies server-sent events from the provider to the client,
// restoring the original values. It fails if the stream ends before [DONE].
func streamReply(w http.ResponseWriter, body io.Reader, red *redaction) error {
	rc := http.NewResponseController(w)
	send := func(data []byte) error {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return err
		}
		return rc.Flush()
	}

	choices := map[string]*streamRestorer{}
	restore := func(index, text string, last bool) string {
		s := choices[index]
		if s == nil {
			s = &streamRestorer{red: red}
			choices[index] = s
		}
		out := s.next(text)
		if last {
			out += s.flush()
		}
		return out
	}

	lines := bufio.NewScanner(body)
	lines.Buffer(nil, maxEventBytes)
	for lines.Scan() {
		data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
		if !ok {
			continue // blank line or comment
		}
		data = bytes.TrimSpace(data)
		if string(data) == "[DONE]" {
			// Normally empty: the finish_reason event has flushed it.
			for index, s := range choices {
				if text := s.flush(); text != "" {
					if err := send(textEvent(index, text)); err != nil {
						return err
					}
				}
			}
			return send(data)
		}
		event, err := editContent(data, "delta", restore)
		if err != nil {
			return err
		}
		if err := send(event); err != nil {
			return err
		}
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("read provider stream: %w", err)
	}
	return errors.New("provider stream ended early")
}

func textEvent(index, text string) []byte {
	b, _ := json.Marshal(map[string]any{
		"object": "chat.completion.chunk",
		"choices": []any{map[string]any{
			"index": json.Number(index), "delta": map[string]string{"content": text}, "finish_reason": nil,
		}},
	})
	return b
}

// editContent rewrites choices[].<field>.content and keeps everything else.
// edit receives the choice's index, its text, and whether it is finished.
func editContent(data []byte, field string, edit func(index, text string, last bool) string) ([]byte, error) {
	var event map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber() // keep numbers exactly as sent
	if err := dec.Decode(&event); err != nil {
		// The JSON error may quote the reply, so it isn't included.
		return nil, errors.New("provider sent invalid JSON")
	}
	choices, _ := event["choices"].([]any)
	for _, c := range choices {
		choice, ok := c.(map[string]any)
		if !ok {
			continue
		}
		index := "0"
		if n, ok := choice["index"].(json.Number); ok {
			index = n.String()
		}
		last := choice["finish_reason"] != nil
		part, _ := choice[field].(map[string]any)
		text, hasText := part["content"].(string)
		if !hasText && !last {
			continue
		}
		out := edit(index, text, last)
		if !hasText && out == "" {
			continue
		}
		if part == nil {
			part = map[string]any{}
			choice[field] = part
		}
		part["content"] = out
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(event); err != nil {
		return nil, errors.New("encode reply")
	}
	return bytes.TrimSpace(b.Bytes()), nil
}
