package config

import "time"

const (
	defaultPort               = 8090
	defaultDrain              = 5 * time.Second
	minCredentialChars        = 16
	defaultSessionTTL         = 7 * 24 * time.Hour
	defaultSessionMaxLifetime = 14 * 24 * time.Hour
	defaultQueryTimeout       = 3 * time.Second
	defaultLockTTL            = 10 * time.Second
	lockTTLSlack              = time.Second
	defaultRateLimitReadMax   = 120
	defaultRateLimitWriteMax  = 20
	defaultChatsTimeout       = 10 * time.Second
	defaultInferenceTimeout   = 60 * time.Second
	defaultPaddleTimeout      = 10 * time.Second
	defaultUsageDailyLimit    = 100
	defaultLogLevel           = "info"
)
