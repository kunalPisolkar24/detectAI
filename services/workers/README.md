# Workers

Queue consumers that turn SQS deliveries into calls on their respective
services. This service has no database, cache, or business rules of its own:
each consumer maps one message to one downstream call. Where `scheduler` is
the time-triggered caller, `workers` is the queue-triggered one.

## Consumers

| Queue | Consumer | Downstream call | Purpose |
|---|---|---|---|
| `payment_events.fifo` | `payments` | `PaymentWorkerService.IngestEvent` on users | store verified Paddle webhooks for batch processing |

Every call carries `x-api-key` and the Connect JSON protocol header. The
`workers` secret `USERS_API_KEY` must have the same value as the users
service `API_KEY`. Payment events are ingested with the `PADDLE_ENVIRONMENT`
configured for this deployment (`sandbox` or `production`); it must match the
users service environment. Structurally invalid events — unmappable here, or
rejected by users as `invalid_argument` — are dropped deliberately instead of
redelivered; all other failures stay queued for retry.

## Planes

`ENV_TYPE` selects the config plane: `dev` reads
`infra/environments/.env` with process-env overrides, `prod` reads the
Secrets Manager blob `detectai/workers/secrets` and the SSM tree
`/detectai/workers/`. Register the plane with `make env` before running.

## Runtimes

One binary, one amd64 image. `cmd/workers` picks the mode from the
environment: Lambda injects `AWS_LAMBDA_RUNTIME_API`, which selects the
`aws-lambda-go` handler; everywhere else the service mode runs.

The service mode boots a persistent Gin server with `/api/v1/health` and
`/api/v1/ready`, plus one long-poll goroutine per configured queue. A batch
is processed sequentially in delivery order; only successful messages are
deleted. Failed messages are left untouched — they reappear after the queue
visibility timeout and redrive to the DLQ after the queue's receive budget.
The dev container expects the ElasticMQ twin for SQS.

In Lambda the same image runs via its entrypoint: one SQS event source
mapping per queue invokes it, the handler routes on the records' queue ARN
and returns partial batch failures, so successes are deleted by the mapping
and failures stay for redelivery. Telemetry is flushed after every
invocation because the container stays warm. Provisioning (ECR, Lambda
function, role, event source mappings, alarms) is intentionally outside
this service.

## Adding a worker

1. Add `internal/consumers/<name>/` implementing `contracts.Consumer`,
   calling its downstream service.
2. Register it in `internal/app/boot/wiring.go` under its queue ARN, and add
   its config keys (queue URL for the dev poller, queue ARN for Lambda).
3. Provision its queue + DLQ and, in prod, one event source mapping on this
   service's single Lambda function rather than a new function.

## Verification

```
gofmt -w .
go vet ./...
make test
make coverage-check
docker build -f Dockerfile .
```
