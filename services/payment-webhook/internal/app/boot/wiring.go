package boot

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"go.uber.org/zap"

	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/config"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/observability/otel"
	"github.com/kunalPisolkar24/detectAI/services/payment-webhook/internal/platform/queue"
)

// NewPublisher binds the SQS transport at boot; SDK bootstrap vars stay ambient.
func NewPublisher(cfg config.Config) (*queue.Service, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background())
	if err != nil {
		return nil, fmt.Errorf("boot: SQS client config: %w", err)
	}
	return queue.NewService(queue.NewSQSAdapter(sqs.NewFromConfig(awsCfg), cfg.QueueURL), cfg.PublishBudget), nil
}

func BootObservability(cfg config.Config, flick string) (observability.Telemetry, *zap.Logger, error) {
	obs, logger, err := otel.Boot(otel.Config{
		Endpoint:       cfg.OTelEndpoint,
		LicenseKey:     cfg.NewRelicKey,
		ServiceName:    cfg.OTelName,
		ServiceVersion: cfg.OTelVersion,
		SampleRatio:    cfg.OTelSampleRatio,
		Level:          cfg.LogLevel,
	}, flick)
	if err != nil {
		return nil, nil, fmt.Errorf("boot: observability: %w", err)
	}
	return obs, logger, nil
}

func NewHTTPServer(cfg config.Config, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: handler,
	}
}
