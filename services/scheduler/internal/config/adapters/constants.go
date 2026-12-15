package adapters

const dotenvFix = "create it with make env (copies infra/environments/.env.example) or fix the file"

const fetchFix = "apply the plane it reads (from tools/orbit: go run ./cmd/orbit apply --plane <floci|aws> scheduler-secrets) and check the runtime role"

// SSMPrefix is the SSM tree the seeding contract provisions for this service.
const SSMPrefix = "/detectai/scheduler/"

// SecretsName is the secrets blob the seeding contract provisions for this service.
const SecretsName = "detectai/scheduler/secrets"
