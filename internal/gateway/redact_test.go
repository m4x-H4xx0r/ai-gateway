package gateway

import (
	"context"
	"testing"
)

func redactText(t *testing.T, texts ...string) ([]string, *redaction) {
	t.Helper()
	var req Request
	var findings [][]Finding
	for _, text := range texts {
		found, err := Regex{}.Detect(context.Background(), text)
		if err != nil {
			t.Fatal(err)
		}
		req.Messages = append(req.Messages, Message{Role: "user", Content: text})
		findings = append(findings, found)
	}
	out, red, err := redact(req, findings)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, m := range out.Messages {
		got = append(got, m.Content)
		if req.Messages[i].Content != texts[i] {
			t.Error("redact changed the original request")
		}
		if back := red.restore(m.Content); back != texts[i] {
			t.Errorf("restored %q, want %q", back, texts[i])
		}
	}
	return got, red
}

func TestRedact(t *testing.T) {
	tests := []struct {
		name        string
		texts, want []string
	}{
		{"nothing to redact", []string{"hello"}, []string{"hello"}},
		{"one email", []string{"Zoë 👋 a@b.com now"}, []string{"Zoë 👋 [EMAIL_1] now"}},
		{"two emails", []string{"a@b.com, c@d.ca"}, []string{"[EMAIL_1], [EMAIL_2]"}},
		{"same email across messages", []string{"a@b.com", "c@d.ca a@b.com"}, []string{"[EMAIL_1]", "[EMAIL_2] [EMAIL_1]"}},
		{"user typed a placeholder", []string{"[EMAIL_1] a@b.com"}, []string{"[EMAIL_1] [EMAIL_2]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := redactText(t, tt.texts...)
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("got %q, want %q", got[i], tt.want[i])
				}
			}
		})
	}
}

func TestRedactOverlappingFindings(t *testing.T) {
	req := Request{Messages: []Message{{Content: "0123456789"}}}
	out, _, err := redact(req, [][]Finding{{
		{Category: "email", Start: 4, End: 8},
		{Category: "email", Start: 2, End: 6},
	}})
	if err != nil || out.Messages[0].Content != "01[EMAIL_1]89" {
		t.Fatalf("got %q, err %v", out.Messages[0].Content, err)
	}
}

func TestRedactRejectsBadFindings(t *testing.T) {
	req := Request{Messages: []Message{{Content: "hello"}}}
	for _, findings := range [][][]Finding{
		nil,
		{{{Start: -1, End: 2}}},
		{{{Start: 2, End: 2}}},
		{{{Start: 0, End: 6}}},
	} {
		if _, _, err := redact(req, findings); err == nil {
			t.Errorf("%v: want an error", findings)
		}
	}
}

// Placeholders can be split anywhere, so this tries every pair of cuts.
func TestStreamRestorerEverySplit(t *testing.T) {
	_, red := redactText(t, "a@b.com c@d.ca")
	text := "x [EMAIL_1][EMAIL_2] [EMA [[EMAIL_1] [EMAIL_9] é [EMAIL_"
	want := "x a@b.comc@d.ca [EMA [a@b.com [EMAIL_9] é [EMAIL_"
	for i := 0; i <= len(text); i++ {
		for j := i; j <= len(text); j++ {
			s := &streamRestorer{red: red}
			got := s.next(text[:i]) + s.next(text[i:j]) + s.next(text[j:]) + s.flush()
			if got != want {
				t.Fatalf("cuts %d and %d: got %q", i, j, got)
			}
		}
	}
}

func TestStreamRestorerHoldsOnlyPossiblePlaceholders(t *testing.T) {
	_, red := redactText(t, "a@b.com")
	s := &streamRestorer{red: red}
	for _, step := range []struct{ piece, want string }{
		{"hello", "hello"},
		{" [EM", " "},
		{"PTY]", "[EMPTY]"},
		{"[EMAIL_1", ""},
		{"]!", "a@b.com!"},
	} {
		if got := s.next(step.piece); got != step.want {
			t.Errorf("after %q: got %q, want %q", step.piece, got, step.want)
		}
	}
}
