// Package queue shapes and delivers events to the payment-events FIFO queue.
package queue

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

// Queue is the transport contract between the Service and the SQS adapter.
type Queue interface {
	Publish(ctx context.Context, message Message) error
}

// SQSClient is the transport interface; the SDK ships no service-wide equivalent.
type SQSClient interface {
	SendMessage(ctx context.Context, params *sqs.SendMessageInput, optFns ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
}
