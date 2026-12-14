# Scheduler

Runs maintenance jobs that each make one API call to the users service. It replaces neither the workers module nor any queue consumer: it has no database, cache, or queue client.

## Jobs

| Name | Users RPC | Purpose |
|---|---|---|
| `session-cleanup` | `UserService.Cleanup` | delete expired and long-revoked sessions |
| `payment-sweep` | `PaymentService.Sweep` | cancel subscriptions past the current period |
| `payment-events-cleanup` | `PaymentService.Cleanup` | delete processed payment events past retention |
| `payment-events-process` | `PaymentWorkerService.ProcessBatch` | claim and process one batch of payment events |

Every call carries `x-api-key` and the Connect JSON protocol header. The `scheduler` secret `USERS_API_KEY` must have the same value as the users service `API_KEY`.

## Planes

`ENV_TYPE` selects the config plane: `dev` reads `infra/environments/.env` with process-env overrides, `prod` reads the Secrets Manager blob `detectai/scheduler/secrets` and the SSM tree `/detectai/scheduler/`. The payment sweep runs against the `PADDLE_ENVIRONMENT`
configured for this deployment (`sandbox` or `production`); it must match the
users service environment.

Register the plane with `make env`, then `make secrets-plan` / `make secrets-apply`. `make run` starts the dev process locally; `make docker-up` runs the distroless container.

## Runtimes

One binary, one amd64 image. `cmd/scheduler` picks the mode from the environment: Lambda injects `AWS_LAMBDA_RUNTIME_API`, which selects the `aws-lambda-go` handler; everywhere else the service mode runs.

The service mode boots a persistent Gin server with `/api/v1/health` and `/api/v1/ready`, plus `robfig/cron`. A job is scheduled only when its `*_SPEC` key is set; unset jobs remain callable through the shared runner but are not fired. Schedules are deliberately unset here — choose them before enabling a job.

In Lambda the same image runs via its entrypoint. EventBridge Scheduler targets it with constant JSON input such as `{"job":"payment-events-process"}`, one rule per job. The handler returns an error on failure so the invocation, retries, and dead-letter handling stay with EventBridge. Telemetry is flushed after every invocation because the container stays warm. The function execution role needs Secrets Manager and SSM read access plus CloudWatch Logs writes, and network reachability to the users service. Provisioning the Lambda, its role, and the schedules is intentionally outside this service.

## Verification

```
gofmt -w .
go vet ./...
make test
make coverage-check
docker build -f Dockerfile .
```
