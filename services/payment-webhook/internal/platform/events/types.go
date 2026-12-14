package events

// Event carries the message-shaping inputs parsed from a Paddle body.
type Event struct {
	ID            string
	Type          string
	Sub           string
	Customer      string
	TransactionID string
	OccurredAt    string
	UserID        string
}
