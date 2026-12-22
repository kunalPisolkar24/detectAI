package queue

const (
	SourcePaddle = "paddle"

	DefaultGroupID = "default"
)

// SQSMessageCeiling is the largest body SQS accepts per message; a larger publish can never succeed.
const SQSMessageCeiling = 256 << 10 // 256 KiB

const (
	attrSource         = "source"
	attrEventType      = "event_type"
	attrEventID        = "event_id"
	attrOccurredAt     = "occurred_at"
	attrSubscriptionID = "subscription_id"
	attrTransactionID  = "transaction_id"
	attrCustomerID     = "customer_id"
	attrUserID         = "user_id"
)

const stringDataType = "String"

const (
	subscriptionGroupPrefix = "subscription:"
	customerGroupPrefix     = "customer:"
)

// Retryable SQS error codes map onto ErrEnqueueUnavailable.
const (
	sqsErrThrottling         = "ThrottlingException"
	sqsErrInternalFailure    = "InternalFailure"
	sqsErrServiceUnavailable = "ServiceUnavailable"
)
