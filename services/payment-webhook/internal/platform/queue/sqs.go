package queue

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/smithy-go"
)

// SQSAdapter publishes one message per call; the send response is the durability point.
type SQSAdapter struct {
	client SQSClient
	url    string
}

func NewSQSAdapter(client SQSClient, url string) *SQSAdapter {
	return &SQSAdapter{client: client, url: url}
}

// Publish maps throttling, the other retryable SQS codes, and transport outages
// onto ErrEnqueueUnavailable — the same 503 + Retry-After as throttling. Dead
// contexts and the remaining codes stay unmapped: a crossed deadline is the
// Service's timeout verdict, and a code that can never succeed must not
// advertise a retry.
func (a *SQSAdapter) Publish(ctx context.Context, message Message) error {
	input := &sqs.SendMessageInput{
		QueueUrl:               aws.String(a.url),
		MessageBody:            aws.String(string(message.Body)),
		MessageDeduplicationId: aws.String(message.DedupID),
		MessageGroupId:         aws.String(message.GroupID),
		MessageAttributes:      messageAttributes(message),
	}
	if _, err := a.client.SendMessage(ctx, input); err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return err
		}
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) {
			switch apiErr.ErrorCode() {
			case sqsErrThrottling, sqsErrInternalFailure, sqsErrServiceUnavailable:
				return ErrEnqueueUnavailable
			}
			return err
		}
		return ErrEnqueueUnavailable
	}
	return nil
}
