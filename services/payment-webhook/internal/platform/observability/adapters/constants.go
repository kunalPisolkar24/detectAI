package adapters

import "time"

const exportInterval = 15 * time.Second

// flushTimeout caps every single flush inside the server's drain window.
const flushTimeout = 5 * time.Second

const meterName = "payment-webhook"
