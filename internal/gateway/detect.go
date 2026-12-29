package gateway

import (
	"cmp"
	"context"
	"regexp"
	"slices"
)

// Finding is one sensitive value. Start and End are byte offsets into the
// scanned text, with End exclusive.
type Finding struct {
	Category string
	Start    int
	End      int
}

// Detector finds sensitive information in text.
type Detector interface {
	Detect(ctx context.Context, text string) ([]Finding, error)
}

var patterns = []struct {
	category string
	re       *regexp.Regexp
}{
	{"email", regexp.MustCompile(`[\p{L}\p{N}._%+-]+@(?:[\p{L}\p{N}_-]+\.)+\p{L}{2,}`)},
	{"credential", regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}`)},
	{"credential", regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{"credential", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36}`)},
	{"credential", regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----`)},
}

// Regex detects emails and common credentials with regular expressions.
type Regex struct{}

// Detect implements Detector. Findings are ordered by position.
func (Regex) Detect(ctx context.Context, text string) ([]Finding, error) {
	var findings []Finding
	for _, p := range patterns {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, m := range p.re.FindAllStringIndex(text, -1) {
			findings = append(findings, Finding{Category: p.category, Start: m[0], End: m[1]})
		}
	}
	slices.SortFunc(findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	return findings, nil
}
