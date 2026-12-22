package queue

import (
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// messageAttributes always sets source and event_type; blank optional ids omit the attribute.
func messageAttributes(message Message) map[string]types.MessageAttributeValue {
	attributes := map[string]types.MessageAttributeValue{
		attrSource:    stringAttribute(message.Source),
		attrEventType: stringAttribute(message.EventType),
	}
	for name, value := range map[string]string{
		attrEventID:        message.EventID,
		attrOccurredAt:     message.OccurredAt,
		attrSubscriptionID: message.SubscriptionID,
		attrTransactionID:  message.TransactionID,
		attrCustomerID:     message.CustomerID,
		attrUserID:         message.UserID,
	} {
		if value != "" {
			attributes[name] = stringAttribute(value)
		}
	}
	return attributes
}

func stringAttribute(value string) types.MessageAttributeValue {
	return types.MessageAttributeValue{DataType: aws.String(stringDataType), StringValue: aws.String(value)}
}
