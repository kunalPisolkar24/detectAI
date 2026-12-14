package observability

const (
	ReasonUnreadable Reason = "unreadable"
	ReasonTooLarge   Reason = "too_large"
)

const (
	AdvisoryNotificationID AdvisoryReason = "notification_id"
	AdvisoryAddressableID  AdvisoryReason = "addressable_id"
)

const (
	PublishSuccess PublishStatus = "success"
	PublishError   PublishStatus = "error"
	PublishTimeout PublishStatus = "timeout"
)
