package adapters

const SSMPrefix = "/detectai/chats/"

const SecretsName = "detectai/chats/secrets"

const fetchFix = "apply the plane it reads (from tools/orbit: go run ./cmd/orbit apply --plane <floci|aws> chats-secrets) and check the runtime role"

const dotenvFix = "create it with make env (copies infra/environments/.env.example) or fix the file"
