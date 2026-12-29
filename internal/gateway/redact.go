package gateway

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// redaction maps placeholders such as [EMAIL_1] to the values they replaced.
// It belongs to one request, so values can't reach another user's reply.
type redaction struct {
	placeholders []string
	replacer     *strings.Replacer
}

// redact returns a copy of req with every finding replaced by a placeholder.
// findings[i] holds the findings for message i. Repeated values share a
// placeholder.
func redact(req Request, findings [][]Finding) (Request, *redaction, error) {
	if len(findings) != len(req.Messages) {
		return Request{}, nil, errors.New("findings do not match messages")
	}
	red := &redaction{}
	var pairs []string
	byValue := map[string]string{}
	counts := map[string]int{}

	placeholder := func(category, value string) string {
		if p, ok := byValue[value]; ok {
			return p
		}
		var p string
		for p == "" || mentions(req, p) {
			counts[category]++
			p = fmt.Sprintf("[%s_%d]", strings.ToUpper(category), counts[category])
		}
		byValue[value] = p
		red.placeholders = append(red.placeholders, p)
		pairs = append(pairs, p, value)
		return p
	}

	out := req
	out.Messages = slices.Clone(req.Messages)
	for i, m := range req.Messages {
		merged, err := merge(findings[i], len(m.Content))
		if err != nil {
			return Request{}, nil, err
		}
		var b strings.Builder
		end := 0
		for _, f := range merged {
			b.WriteString(m.Content[end:f.Start])
			b.WriteString(placeholder(f.Category, m.Content[f.Start:f.End]))
			end = f.End
		}
		b.WriteString(m.Content[end:])
		out.Messages[i].Content = b.String()
	}
	red.replacer = strings.NewReplacer(pairs...)
	return out, red, nil
}

// mentions reports whether the user typed text that looks like placeholder p.
// Using p would then make their text turn into someone's email in the reply.
func mentions(req Request, p string) bool {
	return slices.ContainsFunc(req.Messages, func(m Message) bool {
		return strings.Contains(m.Content, p)
	})
}

// merge sorts findings and joins overlapping ones. It rejects positions
// outside the text, so a faulty detector can't cause a partial redaction.
func merge(findings []Finding, length int) ([]Finding, error) {
	sorted := slices.Clone(findings)
	slices.SortFunc(sorted, func(a, b Finding) int { return cmp.Compare(a.Start, b.Start) })
	var out []Finding
	for _, f := range sorted {
		if f.Start < 0 || f.End <= f.Start || f.End > length {
			return nil, errors.New("finding has an invalid position")
		}
		if n := len(out); n > 0 && f.Start < out[n-1].End {
			out[n-1].End = max(out[n-1].End, f.End)
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// restore puts the original values back into a complete text.
func (r *redaction) restore(text string) string {
	if r == nil {
		return text
	}
	return r.replacer.Replace(text)
}

// streamRestorer restores text that arrives in pieces. It holds back only a
// trailing piece that could be the start of a placeholder.
type streamRestorer struct {
	red  *redaction
	held string
}

// next adds a piece and returns the text that is safe to send.
func (s *streamRestorer) next(piece string) string {
	text := s.held + piece
	cut := len(text)
	if s.red != nil {
		for _, p := range s.red.placeholders {
			for n := min(len(p)-1, len(text)); n > 0; n-- {
				if strings.HasSuffix(text, p[:n]) {
					cut = min(cut, len(text)-n)
					break
				}
			}
		}
	}
	s.held = text[cut:]
	return s.red.restore(text[:cut])
}

// flush returns any held text once the reply is complete.
func (s *streamRestorer) flush() string {
	text := s.held
	s.held = ""
	return text
}
