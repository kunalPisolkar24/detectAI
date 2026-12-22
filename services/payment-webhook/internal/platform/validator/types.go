package validator

// Paddle authenticates raw ingress bodies before any other work.
type Paddle struct {
	secret string
}

// EnvelopeIssues is the one-pass verdict; Missing rejects and Advisory only counts.
type EnvelopeIssues struct {
	Missing  []string
	Advisory []string
}
