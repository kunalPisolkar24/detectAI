package validator

import "time"

// maxSignatureAge is Paddle's ±5 minute freshness window; the exact boundary is
// untested on purpose — a false invalid there is harmless under Paddle's retries.
const maxSignatureAge = 5 * time.Minute

const (
	signatureTSKey = "ts"
	signatureH1Key = "h1"
)

const (
	fieldPayload        = "payload"
	fieldEventID        = "event_id"
	fieldEventType      = "event_type"
	fieldOccurredAt     = "occurred_at"
	fieldData           = "data"
	fieldNotification   = "notification_id"
	advisoryAddressable = "addressable_id"
)

// hardGateFields are the envelope fields whose absence rejects the delivery.
var hardGateFields = []string{fieldEventID, fieldEventType, fieldOccurredAt, fieldData}
