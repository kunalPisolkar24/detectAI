package paddle

const paddleSignatureHeader = "Paddle-Signature"

const (
	msgUnauthorized     = "unauthorized"
	msgPayloadRejected  = "payload rejected by the envelope check"
	msgQueued           = "queued"
	msgQueueUnavailable = "queue unavailable"
	msgUnexpectedError  = "unexpected error"
	msgBodyUnreadable   = "request body is unreadable"
	msgBodyTooLarge     = "request body exceeds %d bytes"
)
