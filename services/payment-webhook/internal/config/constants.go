package config

import "time"

const (
	defaultPort        = 8080
	defaultDrain       = 10 * time.Second
	defaultBodyBound   = int64(1 << 20)
	defaultBudget      = 5 * time.Second
	drainSlack         = 5 * time.Second
	minCredentialChars = 16
	defaultOTelName    = "payment-webhook"
	defaultOTelVersion = "dev"
	defaultSampleRatio = 1.0
	defaultLogLevel    = "info"
)
