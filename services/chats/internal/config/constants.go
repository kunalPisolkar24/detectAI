package config

import "time"

const (
	defaultPort        = 8090
	defaultDrain       = 10 * time.Second
	minCredentialChars = 16
	defaultOTelName    = "chats"
	defaultOTelVersion = "dev"
	defaultSampleRatio = 1.0

	defaultMongoDatabase = "chat_db"

	defaultLockTTL        = 10 * time.Second
	mongoSelectionTimeout = 5 * time.Second
	lockTTLSlack          = time.Second

	defaultRateLimitReadMax   = 600
	defaultRateLimitCreateMax = 10
	defaultRateLimitWriteMax  = 60
)
