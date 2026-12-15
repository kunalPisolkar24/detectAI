package adapters

const SSMPrefix = "/detectai/workers/"

const SecretsName = "detectai/workers/secrets"

const fetchFix = "apply the plane it reads (from tools/orbit: go run ./cmd/orbit apply --plane <floci|aws> workers-secrets) and check the runtime role"

const dotenvFix = "create it with make env (copies infra/environments/.env.example) or fix the file"
