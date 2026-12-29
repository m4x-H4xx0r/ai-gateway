package main

import (
	"strings"
	"testing"
)

func TestDemo(t *testing.T) {
	tests := []struct {
		name, prompt string
		want         []string
	}{
		{"email", "Write to jane@example.com", []string{"  Write to [EMAIL_1]\n", "Here is a draft to jane@example.com:"}},
		{"credential", "key sk-" + strings.Repeat("x", 24), []string{"(nothing)", "Forbidden (block)"}},
		{"clean", "hello", []string{"  hello\n\nYOU GOT BACK\n  This is a canned reply."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			if err := run(&out, tt.prompt, 0); err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q in:\n%s", want, out.String())
				}
			}
		})
	}
}
