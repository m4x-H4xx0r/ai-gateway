package gateway

// Action is the decision for a request.
type Action string

// The actions a policy can choose.
const (
	Allow  Action = "allow"
	Redact Action = "redact"
	Block  Action = "block"
)

// Policy chooses an action for a set of findings.
type Policy interface {
	Decide(findings []Finding) (Action, error)
}

// RedactEmails redacts requests whose only findings are emails, and blocks
// requests with any other finding, such as a credential.
type RedactEmails struct{}

// Decide implements Policy.
func (RedactEmails) Decide(findings []Finding) (Action, error) {
	action := Allow
	for _, f := range findings {
		if f.Category != "email" {
			return Block, nil
		}
		action = Redact
	}
	return action, nil
}
