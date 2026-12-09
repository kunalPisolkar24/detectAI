package main

import (
	"log"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/app/boot"
)

// One binary serves both planes: Lambda injects AWS_LAMBDA_RUNTIME_API into
// the execution environment, everywhere else the service mode runs.
func main() {
	if boot.IsLambdaEnvironment() {
		lambda.Start(boot.LambdaHandler())
		return
	}
	if err := boot.Run(); err != nil {
		log.Fatal(err)
	}
}
