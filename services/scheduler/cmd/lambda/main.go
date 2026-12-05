package main

import (
	"github.com/aws/aws-lambda-go/lambda"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/app/boot"
)

func main() {
	lambda.Start(boot.LambdaHandler())
}
