package adapters

const SSMPrefix = "/detectai/payment-webhook/"

const SecretsName = "detectai/payment-webhook/secrets"

const fetchFix = "seed the payment-webhook-secrets component through Orbit (see docs/guides/secrets.md) and check the runtime role"

const dotenvFix = "create it with make env (copies infra/environments/.env.example) or fix the file"
